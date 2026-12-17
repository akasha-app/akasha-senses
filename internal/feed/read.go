package feed

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"regexp"
	"time"

	"github.com/akasha-app/akasha-senses/internal/config"
	"github.com/akasha-app/akasha-senses/internal/sessions"
	"github.com/akasha-app/akasha-senses/internal/storage"
)

var (
	ErrInvalidConsumer = errors.New("invalid_consumer")
	ErrUnknownSequence = errors.New("unknown_sequence")

	consumerName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
)

type Page struct {
	Consumer string        `json:"consumer"`
	Changes  []Change      `json:"changes"`
	More     bool          `json:"more"`
	Missed   bool          `json:"missed"`
	Errors   []SourceError `json:"errors"`
}

type position struct {
	exists  bool
	acked   int64
	expired int64
}

func (p position) from() int64 { return max(p.acked, p.expired) }

func (e *Engine) position(consumer string) (position, error) {
	if !consumerName.MatchString(consumer) {
		return position{}, ErrInvalidConsumer
	}
	var p position
	rows, err := e.Store.Query("SELECT value FROM meta WHERE key='expired_through'")
	if err != nil {
		return p, err
	}
	p.expired = storage.Number(rows[0][0])
	rows, err = e.Store.Query("SELECT acked FROM consumers WHERE name=?", consumer)
	if err != nil {
		return p, err
	}
	if len(rows) == 1 {
		p.exists, p.acked = true, storage.Number(rows[0][0])
	}
	return p, nil
}

// Changes returns the consumer's unacknowledged changes without consuming
// them; only Ack moves its position.
func (e *Engine) Changes(consumer string, limit int) (Page, error) {
	page := Page{Consumer: consumer, Changes: []Change{}, Errors: []SourceError{}}
	// Expiry depends only on time, so a read without a sync applies it too.
	if err := e.expire(); err != nil {
		return page, err
	}
	p, err := e.position(consumer)
	if err != nil {
		return page, err
	}
	page.Missed = p.exists && p.acked < p.expired
	if !p.exists {
		// Registering on first read lets a later expiry be reported as missed
		// even if the consumer never acknowledges anything.
		if _, err := e.Store.Exec("INSERT OR IGNORE INTO consumers(name,acked) VALUES(?,?)", consumer, p.expired); err != nil {
			return page, err
		}
	}
	// Hidden changes do not count toward the limit, so read on until the page
	// is full; otherwise a run of hidden changes would block later ones.
	for after := p.from(); len(page.Changes) <= limit; {
		rows, err := e.Store.Query("SELECT seq,body,root,real,rules FROM changes WHERE seq>? ORDER BY seq LIMIT ?", after, limit+1)
		if err != nil {
			return page, err
		}
		if len(rows) == 0 {
			break
		}
		for _, row := range rows {
			var c Change
			if err := json.Unmarshal([]byte(row[1]), &c); err != nil {
				return page, err
			}
			c.Seq = storage.Number(row[0])
			after = c.Seq
			if visible, ok := e.visible(c, row[2], row[3], row[4] == rules(e.Config.Exclude)); ok {
				page.Changes = append(page.Changes, visible)
			}
		}
	}
	if len(page.Changes) > limit {
		page.More, page.Changes = true, page.Changes[:limit]
	}
	return page, nil
}

func (e *Engine) Ack(consumer string, seq int64) (int64, error) {
	p, err := e.position(consumer)
	if err != nil {
		return 0, err
	}
	rows, err := e.Store.Query("SELECT COALESCE((SELECT seq FROM sqlite_sequence WHERE name='changes'),0)")
	if err != nil {
		return 0, err
	}
	if seq < 0 || seq > storage.Number(rows[0][0]) {
		return 0, ErrUnknownSequence
	}
	acked := max(p.acked, seq)
	if !p.exists {
		acked = max(p.expired, seq)
	}
	_, err = e.Store.Exec("INSERT INTO consumers(name,acked) VALUES(?,?) ON CONFLICT(name) DO UPDATE SET acked=MAX(acked,excluded.acked)", consumer, acked)
	return acked, err
}

type SourceStatus struct {
	Source  string `json:"source"`
	Kind    string `json:"kind"`
	LastRun string `json:"last_run,omitempty"`
	Error   string `json:"error,omitempty"`
}

type ConsumerStatus struct {
	Consumer string `json:"consumer"`
	Acked    int64  `json:"acked"`
	Waiting  int64  `json:"waiting"`
}

type Status struct {
	Sources   []SourceStatus   `json:"sources"`
	Consumers []ConsumerStatus `json:"consumers"`
}

func (e *Engine) Status() (Status, error) {
	status := Status{Sources: []SourceStatus{}, Consumers: []ConsumerStatus{}}
	if err := e.expire(); err != nil {
		return status, err
	}
	for _, src := range e.Config.Sources {
		s := SourceStatus{Source: src.ID, Kind: src.Kind}
		rows, err := e.Store.Query("SELECT last_run,last_error FROM sources WHERE id=?", src.ID)
		if err != nil {
			return status, err
		}
		if len(rows) == 1 && rows[0][0] != "0" {
			s.LastRun = time.Unix(storage.Number(rows[0][0]), 0).UTC().Format(time.RFC3339)
			s.Error = rows[0][1]
		}
		status.Sources = append(status.Sources, s)
	}
	rows, err := e.Store.Query("SELECT name,acked,(SELECT COUNT(*) FROM changes WHERE seq>MAX(acked,(SELECT CAST(value AS INTEGER) FROM meta WHERE key='expired_through'))) FROM consumers ORDER BY name")
	if err != nil {
		return status, err
	}
	for _, row := range rows {
		status.Consumers = append(status.Consumers, ConsumerStatus{Consumer: row[0], Acked: storage.Number(row[1]), Waiting: storage.Number(row[2])})
	}
	return status, nil
}

type SourceError struct {
	Source string `json:"source"`
	Error  string `json:"error"`
}

// visible applies the current exclusions again, so material excluded after a
// change was recorded is not returned. Under exclusions that changed since,
// a diff or cut text cannot be checked in full and is withheld.
func (e *Engine) visible(c Change, root, real string, checked bool) (Change, bool) {
	ex := e.Config.Exclude
	if !checked && (c.Diff != "" || c.Truncated) {
		return c, false
	}
	if c.Location != "" && excludesPath(ex, c.Location) {
		return c, false
	}
	if c.Kind == config.KindMarkdown && e.excludedNote(c.Source, root, real, c.Entity) {
		return c, false
	}
	if (c.Text != nil && ex.ExcludesText(*c.Text)) || ex.ExcludesText(c.Diff) {
		return c, false
	}
	if c.Entries == nil {
		return c, true
	}
	var entries []sessions.Entry
	for _, entry := range c.Entries {
		if !excludedEntry(ex, entry) && (checked || !entry.Truncated) {
			entries = append(entries, entry)
		}
	}
	c.Entries = entries
	return c, len(entries) > 0
}

// excludedNote judges the whole current note, because a diff shows only the
// lines near an edit and may omit the text that excludes the note. real is
// where root pointed when the change was recorded; the link may point
// elsewhere now.
func (e *Engine) excludedNote(source, root, real, entity string) bool {
	ex := e.Config.Exclude
	if excludesPath(ex, filepath.Join(root, entity)) || excludesPath(ex, filepath.Join(real, entity)) {
		return true
	}
	rows, err := e.Store.Query("SELECT body IS NULL,COALESCE(body,'') FROM snapshots WHERE source=? AND entity=?", source, entity)
	if err != nil || len(rows) == 0 {
		return err != nil
	}
	return rows[0][0] == "1" || ex.ExcludesText(rows[0][1])
}
