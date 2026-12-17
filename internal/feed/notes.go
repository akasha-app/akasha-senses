package feed

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/akasha-app/akasha-senses/internal/textdiff"
)

type snapshot struct {
	Hash string
	// Body is nil when the content was excluded and therefore never kept.
	Body *string
}

func (r *run) snapshots() (map[string]*snapshot, error) {
	rows, err := r.tx.Query("SELECT entity,hash,body IS NULL,COALESCE(body,'') FROM snapshots WHERE source=?", r.src.ID)
	if err != nil {
		return nil, err
	}
	known := map[string]*snapshot{}
	for _, row := range rows {
		s := &snapshot{Hash: row[1]}
		if row[2] == "0" {
			body := row[3]
			s.Body = &body
		}
		known[row[0]] = s
	}
	return known, nil
}

func (r *run) keep(entity, hash string, body *string) error {
	var value any
	if body != nil {
		value = *body
	}
	_, err := r.tx.Exec("INSERT INTO snapshots(source,entity,hash,body) VALUES(?,?,?,?) ON CONFLICT(source,entity) DO UPDATE SET hash=excluded.hash,body=excluded.body", r.src.ID, entity, hash, value)
	return err
}

func (r *run) forget(entity string) error {
	_, err := r.tx.Exec("DELETE FROM snapshots WHERE source=? AND entity=?", r.src.ID, entity)
	return err
}

func (r *run) notes() error {
	if info, err := os.Stat(r.src.Root); err != nil || !info.IsDir() {
		return sourceError(ErrUnreadable)
	}
	known, err := r.snapshots()
	if err != nil {
		return err
	}
	ex := r.engine.Config.Exclude
	seen := map[string]bool{}
	complete := true
	walkErr := walk(r.src.Root, resolved(ex).ExcludesPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == r.src.Root {
				return err
			}
			r.note(ErrUnreadable)
			complete = false
			if d != nil && d.IsDir() {
				rel, _ := filepath.Rel(r.src.Root, path)
				if err := r.pending(pendingDir(rel), known[pendingDir(rel)]); err != nil {
					return err
				}
				return filepath.SkipDir
			}
			return nil
		}
		if ex.ExcludesPath(path) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || filepath.Ext(path) != ".md" {
			return nil
		}
		rel, _ := filepath.Rel(r.src.Root, path)
		seen[rel] = true
		if info, err := d.Info(); err == nil && info.Size() > maxSourceBytes {
			r.note(ErrTooLarge)
			return r.pending(rel, known[rel])
		}
		data, err := os.ReadFile(path)
		if err != nil {
			r.note(ErrUnreadable)
			complete = false
			return r.pending(rel, known[rel])
		}
		prev := known[rel]
		if prev == nil && underPendingDir(known, rel) {
			prev = &snapshot{}
		}
		return r.noteFile(rel, string(data), prev)
	})
	if walkErr != nil {
		return sourceError(ErrUnreadable)
	}
	// A partial walk cannot tell a missing note from an unreadable one.
	if !complete {
		return nil
	}
	for entity, prev := range known {
		if seen[entity] {
			continue
		}
		if !r.quiet && prev.Body != nil && !excludesPath(ex, filepath.Join(r.src.Root, entity)) {
			if err := r.record(Change{ID: newID(), Entity: entity, Change: Deleted}); err != nil {
				return err
			}
		}
		if err := r.forget(entity); err != nil {
			return err
		}
	}
	return nil
}

func (r *run) noteFile(entity, text string, prev *snapshot) error {
	ex := r.engine.Config.Exclude
	hash := digest([]byte(text))
	excluded := ex.ExcludesText(text)
	if prev != nil && prev.Body != nil && ex.ExcludesText(*prev.Body) {
		prev.Body = nil
	}
	if excluded {
		if err := r.withdraw(entity); err != nil {
			return err
		}
	}
	if prev != nil && prev.Hash == hash {
		if excluded {
			return r.keep(entity, hash, nil)
		}
		if prev.Body == nil {
			return r.keep(entity, hash, &text)
		}
		return nil
	}
	body := &text
	if excluded {
		body = nil
	}
	if err := r.keep(entity, hash, body); err != nil {
		return err
	}
	if r.quiet || excluded || (prev != nil && prev.Hash == "") {
		return nil
	}
	limit := r.engine.Config.MaxTextBytes
	c := Change{Entity: entity}
	switch {
	case prev == nil:
		c.Change = Created
		c.ID = newID()
		shown, cut := truncate(text, limit)
		c.Text, c.Truncated = &shown, cut
	case prev.Body != nil:
		c.Change = Updated
		c.ID = newID()
		c.Diff, c.Truncated = truncate(textdiff.Unified(*prev.Body, text), limit)
		if c.Diff == "" {
			return nil
		}
	default:
		c.Change = Updated
		c.ID = newID()
		shown, cut := truncate(text, limit)
		c.Text, c.Truncated = &shown, cut
	}
	return r.record(c)
}

// withdraw removes recorded changes of a note that now matches an exclusion;
// even lines that do not contain the excluded text belong to that note.
func (r *run) withdraw(entity string) error {
	_, err := r.tx.Exec("DELETE FROM changes WHERE source=? AND json_extract(body,'$.entity')=?", r.src.ID, entity)
	return err
}

// pending marks a note the quiet first run could not read, so the content it
// held before the source was added is not reported once it can be read.
func (r *run) pending(entity string, prev *snapshot) error {
	if !r.quiet || prev != nil {
		return nil
	}
	return r.keep(entity, "", nil)
}
