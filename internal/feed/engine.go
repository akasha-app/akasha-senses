// Package feed detects changes in configured sources, records them, and serves
// them to consumers until each acknowledges them.
package feed

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/akasha-app/akasha-senses/internal/config"
	"github.com/akasha-app/akasha-senses/internal/storage"
)

const (
	ErrUnreadable = "unreadable"
	ErrTooLarge   = "too_large"

	maxSourceBytes  = 16 << 20
	maxChunkEntries = 50
)

type Engine struct {
	Store  *storage.Store
	Config *config.Config
	Now    func() time.Time
}

type SourceResult struct {
	Source  string `json:"source"`
	Changes int    `json:"changes"`
	Error   string `json:"error,omitempty"`
}

// sourceError aborts a source's run: nothing it found is recorded and its
// previous state stays the baseline.
type sourceError string

func (e sourceError) Error() string { return string(e) }

type run struct {
	engine   *Engine
	src      config.Source
	tx       *storage.Tx
	quiet    bool
	observed int64
	count    int
	problem  string
	places   map[string]bool
}

func (r *run) note(problem string) {
	if r.problem == "" {
		r.problem = problem
	}
}

func (e *Engine) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

func (e *Engine) Sync() ([]SourceResult, error) {
	unlock, err := e.Store.LockSync()
	if err != nil {
		return nil, err
	}
	defer unlock()
	if err := e.forgetRemovedSources(); err != nil {
		return nil, err
	}
	results := []SourceResult{}
	for _, src := range e.Config.Sources {
		results = append(results, e.syncSource(src))
	}
	return results, e.expire()
}

func (e *Engine) syncSource(src config.Source) SourceResult {
	result := SourceResult{Source: src.ID}
	observed := e.now().Unix()
	var r *run
	err := e.Store.Transaction(func(tx *storage.Tx) error {
		r = &run{engine: e, src: src, tx: tx, observed: observed}
		rows, err := tx.Query("SELECT scope FROM sources WHERE id=?", src.ID)
		if err != nil {
			return err
		}
		if len(rows) == 0 || rows[0][0] != src.Scope() {
			r.quiet = !src.Backfill
			for _, table := range []string{"streams", "snapshots"} {
				if _, err := tx.Exec("DELETE FROM "+table+" WHERE source=?", src.ID); err != nil {
					return err
				}
			}
			if _, err := tx.Exec("INSERT INTO sources(id,scope) VALUES(?,?) ON CONFLICT(id) DO UPDATE SET scope=excluded.scope", src.ID, src.Scope()); err != nil {
				return err
			}
		}
		switch src.Kind {
		case config.KindClaude, config.KindCodex:
			return r.sessions()
		default:
			return r.notes()
		}
	})
	var se sourceError
	switch {
	case errors.As(err, &se):
		result.Error = string(se)
	case err != nil:
		result.Error = ErrUnreadable
	default:
		result.Changes = r.count
		result.Error = r.problem
	}
	e.recordRun(src.ID, result.Error)
	return result
}

func (e *Engine) recordRun(source, problem string) {
	// An empty scope never matches, so a source whose first run failed still
	// starts quietly once it can be read.
	e.Store.Exec("INSERT INTO sources(id,scope,last_run,last_error) VALUES(?,'',?,?) ON CONFLICT(id) DO UPDATE SET last_run=excluded.last_run,last_error=excluded.last_error", source, e.now().Unix(), problem)
}

func (r *run) record(c Change) error {
	c.Source = r.src.ID
	c.Kind = r.src.Kind
	c.ObservedAt = time.Unix(r.observed, 0).UTC().Format(time.RFC3339)
	body, err := json.Marshal(c)
	if err != nil {
		return err
	}
	n, err := r.tx.Exec("INSERT OR IGNORE INTO changes(id,source,observed,root,real,rules,body) VALUES(?,?,?,?,?,?,?)", c.ID, c.Source, r.observed, r.src.Root, realPath(r.src.Root), rules(r.engine.Config.Exclude), string(body))
	r.count += int(n)
	return err
}

func (e *Engine) forgetRemovedSources() error {
	rows, err := e.Store.Query("SELECT id FROM sources")
	if err != nil {
		return err
	}
	configured := map[string]bool{}
	for _, s := range e.Config.Sources {
		configured[s.ID] = true
	}
	for _, row := range rows {
		if configured[row[0]] {
			continue
		}
		for _, table := range []string{"streams", "snapshots"} {
			if _, err := e.Store.Exec("DELETE FROM "+table+" WHERE source=?", row[0]); err != nil {
				return err
			}
		}
		if _, err := e.Store.Exec("DELETE FROM sources WHERE id=?", row[0]); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) expire() error {
	cutoff := e.now().Unix() - int64(e.Config.RetentionDays)*24*60*60
	return e.Store.Transaction(func(tx *storage.Tx) error {
		rows, err := tx.Query("SELECT COALESCE(MAX(seq),0) FROM changes WHERE observed<?", cutoff)
		if err != nil {
			return err
		}
		through := storage.Number(rows[0][0])
		if through == 0 {
			return nil
		}
		if _, err := tx.Exec("DELETE FROM changes WHERE seq<=?", through); err != nil {
			return err
		}
		_, err = tx.Exec("UPDATE meta SET value=MAX(CAST(value AS INTEGER),?) WHERE key='expired_through'", through)
		return err
	})
}

// rules fingerprints the exclusions a change was recorded under, so a reader
// can tell which changes were never checked against the current ones.
func rules(ex config.Exclude) string {
	data, _ := json.Marshal(ex)
	return digest(data)
}

// walk reads below root even when root itself is a symbolic link, which
// filepath.WalkDir would otherwise report as a single non-directory entry.
// skip sees the resolved path, so a link cannot alias an excluded directory.
func walk(root string, skip func(string) bool, fn fs.WalkDirFunc) error {
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	return filepath.WalkDir(resolved, func(path string, d fs.DirEntry, err error) error {
		if err == nil && skip(path) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(resolved, path)
		return fn(filepath.Join(root, rel), d, err)
	})
}

// pendingDir is the entity that marks a directory the quiet first run could
// not list. Entities are files, so the trailing separator cannot collide.
func pendingDir(rel string) string { return rel + string(filepath.Separator) }

// underPendingDir reports whether rel lies below such a directory, so content
// it held before the source was added is not reported once it can be read.
func underPendingDir[T any](known map[string]T, rel string) bool {
	for entity := range known {
		if strings.HasSuffix(entity, string(filepath.Separator)) && strings.HasPrefix(rel, entity) {
			return true
		}
	}
	return false
}

// resolved adds each excluded path with its links resolved, so a path reached
// through another link still matches.
func resolved(ex config.Exclude) config.Exclude {
	paths := append([]string{}, ex.Paths...)
	for _, p := range ex.Paths {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			paths = append(paths, r)
		}
	}
	ex.Paths = paths
	return ex
}

// excludesPath also compares the path with its links resolved, so a directory
// recorded or configured under another name stays excluded. A path that no
// longer exists is resolved through its nearest existing ancestor.
func excludesPath(ex config.Exclude, path string) bool {
	if ex.ExcludesPath(path) {
		return true
	}
	if len(ex.Paths) == 0 {
		return false
	}
	return resolved(ex).ExcludesPath(realPath(path))
}

func realPath(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	parent := filepath.Dir(path)
	if parent == path {
		return path
	}
	return filepath.Join(realPath(parent), filepath.Base(path))
}

func (r *run) excludesPlace(location string) bool {
	if r.places == nil {
		r.places = map[string]bool{}
	}
	excluded, ok := r.places[location]
	if !ok {
		excluded = excludesPath(r.engine.Config.Exclude, location)
		r.places[location] = excluded
	}
	return excluded
}
