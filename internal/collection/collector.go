package collection

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/akasha-app/akasha-senses/internal/adapters"
	"github.com/akasha-app/akasha-senses/internal/config"
	"github.com/akasha-app/akasha-senses/internal/formats"
	"github.com/akasha-app/akasha-senses/internal/identity"
	"github.com/akasha-app/akasha-senses/internal/model"
	"github.com/akasha-app/akasha-senses/internal/policy"
	"github.com/akasha-app/akasha-senses/internal/storage"
)

func gap(s *storage.Store, source, object string, position int64, reason string) {
	s.Exec("INSERT OR IGNORE INTO coverage(source,object,position,reason) VALUES(?,?,?,?)", source, object, position, reason)
}
func Collect(ctx context.Context, s *storage.Store, c config.Config) error {
	files, bodyBytes, entries := 0, 0, 0
	var failures []error
	start := 0
	offsetRows, _ := s.Query("SELECT value FROM meta WHERE key='collection_source_offset'")
	if len(offsetRows) > 0 {
		start = int(storage.Number(offsetRows[0][0]))
	}
	defer s.Exec("INSERT INTO meta VALUES('collection_source_offset',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", (start+1)%len(c.Sources))
	for index := range c.Sources {
		source := c.Sources[(start+index)%len(c.Sources)]
		if !source.Collect || policy.PathDenied(c, source.Root) {
			continue
		}
		adapter, ok := adapters.Lookup(source.Kind)
		if !ok {
			return errors.New("unsupported acquisition adapter")
		}
		rows, err := s.Query("SELECT generation FROM sources WHERE id=?", source.ID)
		if err != nil {
			return err
		}
		generation := int64(1)
		if len(rows) > 0 {
			generation = storage.Number(rows[0][0])
		}
		pending, _ := s.Query("SELECT COUNT(*) FROM traversal WHERE source=?", source.ID)
		queued, _ := s.Query("SELECT COUNT(*) FROM pending_files WHERE source=?", source.ID)
		probe, _ := s.Query("SELECT value FROM meta WHERE key=?", "scan_probe:"+source.ID)
		lastProbe := int64(0)
		if len(probe) > 0 {
			lastProbe = storage.Number(probe[0][0])
		}
		stamp := ""
		if info, err := os.Stat(source.Root); err == nil {
			stamp = info.ModTime().UTC().Format(time.RFC3339Nano)
		}
		oldStamp, _ := s.Query("SELECT value FROM meta WHERE key=?", "scan_stamp:"+source.ID)
		changed := len(oldStamp) == 0 || oldStamp[0][0] != stamp
		rescan := len(queued) == 0 || queued[0][0] == "0" || changed || time.Now().Unix()-lastProbe >= int64(c.Runner.ScanSeconds)
		if len(pending) > 0 && pending[0][0] == "0" && rescan {
			generation++
			s.Exec("UPDATE sources SET generation=? WHERE id=?", generation, source.ID)
			s.Exec("INSERT INTO traversal(source,path) VALUES(?,?)", source.ID, source.Root)
			s.Exec("INSERT INTO meta VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", "scan_probe:"+source.ID, time.Now().Unix())
			s.Exec("INSERT INTO meta VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", "scan_stamp:"+source.ID, stamp)
		}
		for entries < c.Runner.CollectFiles*2 {
			if err := ctx.Err(); err != nil {
				return err
			}
			dirs, err := s.Query("SELECT path,offset,stamp FROM traversal WHERE source=? ORDER BY path LIMIT 1", source.ID)
			if err != nil {
				return err
			}
			if len(dirs) == 0 {
				break
			}
			path := dirs[0][0]
			offset := storage.Number(dirs[0][1])
			if policy.PathDenied(c, path) {
				s.Exec("DELETE FROM traversal WHERE source=? AND path=?", source.ID, path)
				continue
			}
			fd, err := os.Open(path)
			if err != nil {
				gap(s, source.ID, path, 0, "directory_unavailable")
				failures = append(failures, errors.New("collection has coverage gaps"))
				break
			}
			info, err := fd.Stat()
			if err != nil {
				fd.Close()
				return err
			}
			stamp := info.ModTime().UTC().Format(time.RFC3339Nano)
			if dirs[0][2] != "" && dirs[0][2] != stamp {
				gap(s, source.ID, path, offset, "directory_changed")
				offset = 0
			}
			remaining := offset
			for remaining > 0 {
				n := min(remaining, 128)
				skipped, skipErr := fd.ReadDir(int(n))
				remaining -= int64(len(skipped))
				if skipErr != nil {
					break
				}
			}
			batch, readErr := fd.ReadDir(min(128, c.Runner.CollectFiles*2-entries))
			fd.Close()
			entries += len(batch)
			if readErr != nil && readErr != io.EOF {
				gap(s, source.ID, path, offset, "enumeration_incomplete")
				failures = append(failures, errors.New("collection has coverage gaps"))
				break
			}
			current, err := config.Current(c)
			if err != nil {
				return err
			}
			currentSource, ok := current.Source(source.ID)
			if !ok || !currentSource.Collect {
				return errors.New("collection policy changed")
			}
			c = current
			err = s.Transaction(func(tx *storage.Tx) error {
				for _, entry := range batch {
					child := filepath.Join(path, entry.Name())
					if entry.Type()&os.ModeSymlink != 0 || policy.PathDenied(c, child) || within(child, filepath.Dir(filepath.Dir(s.Path))) {
						continue
					}
					if entry.IsDir() {
						if _, e := tx.Exec("INSERT OR IGNORE INTO traversal(source,path) VALUES(?,?)", source.ID, child); e != nil {
							return e
						}
					} else if strings.ToLower(filepath.Ext(child)) == adapter.Extension() {
						if _, e := tx.Exec("INSERT INTO pending_files(source,path,seen) VALUES(?,?,?) ON CONFLICT(source,path) DO UPDATE SET seen=excluded.seen", source.ID, child, generation); e != nil {
							return e
						}
						tx.Exec("UPDATE objects SET seen=? WHERE source=? AND path=?", generation, source.ID, child)
					}
				}
				if readErr == io.EOF {
					_, e := tx.Exec("DELETE FROM traversal WHERE source=? AND path=?", source.ID, path)
					return e
				}
				_, e := tx.Exec("UPDATE traversal SET offset=?,stamp=? WHERE source=? AND path=?", offset+int64(len(batch)), stamp, source.ID, path)
				return e
			})
			if err != nil {
				return err
			}
		}
		cursorRows, _ := s.Query("SELECT value FROM meta WHERE key=?", "file_cursor:"+source.ID)
		cursor := ""
		if len(cursorRows) > 0 {
			cursor = cursorRows[0][0]
		}
		jobs, err := s.Query("SELECT path FROM pending_files WHERE source=? ORDER BY CASE WHEN path>? THEN 0 ELSE 1 END,path LIMIT ?", source.ID, cursor, c.Runner.CollectFiles-files)
		if err != nil {
			return err
		}
		for _, job := range jobs {
			if files >= c.Runner.CollectFiles || bodyBytes >= c.Runner.CollectBytes {
				break
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			path := job[0]
			files++
			info, err := os.Lstat(path)
			if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
				gap(s, source.ID, path, 0, "file_unavailable")
				s.Exec("DELETE FROM pending_files WHERE source=? AND path=?", source.ID, path)
				failures = append(failures, errors.New("collection has coverage gaps"))
				continue
			}
			if bodyBytes+int(info.Size()) > c.Runner.CollectBytes {
				continue
			}
			var checkpoint adapters.Checkpoint
			old, _ := s.Query("SELECT checkpoint,denied FROM objects WHERE source=? AND path=?", source.ID, path)
			if len(old) > 0 {
				if err := json.Unmarshal([]byte(old[0][0]), &checkpoint); err != nil {
					return errors.New("corrupt acquisition checkpoint")
				}
			}
			page, err := adapter.Read(source.ID, path, path, checkpoint, 1000)
			bodyBytes += page.Bytes
			if err != nil {
				gap(s, source.ID, path, 0, "file_unreadable")
				failures = append(failures, errors.New("collection has coverage gaps"))
				continue
			}
			if page.Gap != "" {
				gap(s, source.ID, path, page.Checkpoint.Offset, page.Gap)
				failures = append(failures, errors.New("collection has coverage gaps"))
			}
			paths := []string{path}
			deniedCalls := map[string]bool{}
			calls := map[string]bool{}
			callEvents := map[string]formats.Event{}
			callCounts := map[string]int{}
			if !adapter.IsDocument() {
				for _, line := range bytes.Split(page.Prefix, []byte{'\n'}) {
					if len(line) == 0 {
						continue
					}
					record, e := formats.Decode(adapter.Format(), line)
					if e != nil {
						continue
					}
					paths = append(paths, record.Paths...)
					for _, event := range record.Events {
						if event.Kind == "tool_call" {
							calls[event.CallID] = true
							callEvents[event.CallID] = event
							callCounts[event.CallID]++
							deniedCalls[event.CallID] = deniedCalls[event.CallID] || policy.TextDenied(c, string(line)) || record.Omit != ""
						}
					}
				}
			}
			for id, event := range callEvents {
				deniedCalls[id] = deniedCalls[id] || eventDenied(c, event, paths)
			}
			deniedScope := len(old) > 0 && old[0][1] == "1"
			for _, p := range paths {
				if !filepath.IsAbs(p) || policy.PathDenied(c, p) {
					deniedScope = true
				}
			}
			if !adapter.IsDocument() && len(c.Policy.ExcludePaths) > 0 && len(paths) < 2 {
				deniedScope = true
			}
			var admitted []model.Raw
			type denial struct {
				position int64
				reason   string
			}
			var denials []denial
			boundary := int64(-1)
			barriers, _ := s.Query("SELECT MAX(position) FROM barriers WHERE source=? AND object=? AND generation=? AND position<?", source.ID, path, page.Checkpoint.Generation, checkpoint.Offset)
			if len(barriers) > 0 && barriers[0][0] != "" {
				boundary = storage.Number(barriers[0][0])
			}
			for _, raw := range page.Records {
				record, e := formats.Decode(adapter.Format(), raw.Data)
				reason := ""
				if deniedScope {
					reason = "scope_denied"
				} else if e != nil {
					reason = "unsupported_record"
				} else if record.Omit != "" {
					reason = record.Omit
				} else if policy.TextDenied(c, string(raw.Data)) {
					reason = "content_denied"
				}
				if reason == "" {
					for _, event := range record.Events {
						if event.Kind == "tool_result" && (!calls[event.CallID] || callCounts[event.CallID] != 1) {
							reason = "missing_call_policy"
						}
						if eventDenied(c, event, paths) || deniedCalls[event.CallID] {
							reason = "event_denied"
							break
						}
					}
				}
				if reason == "missing_call_policy" {
					page.Checkpoint.Offset = raw.Position
					page.Checkpoint.Prefix = identity.Hash(page.Prefix[:raw.Position])
					page.More = true
					gap(s, source.ID, path, raw.Position, reason)
					break
				}
				if reason != "" {
					denials = append(denials, denial{raw.Position, reason})
					boundary = raw.Position
					continue
				}
				raw.Paths = append([]string{}, paths...)
				raw.LocationKnown = len(paths) > 1
				for _, event := range record.Events {
					if event.Tool != "" {
						raw.Tools = append(raw.Tools, event.Tool)
					}
					if event.Kind == "tool_call" {
						raw.Paths = append(raw.Paths, policy.Paths([]byte(event.Text))...)
						raw.Paths = append(raw.Paths, policy.RelativePaths(event.Text, paths)...)
					}
					if event.Kind == "tool_result" {
						call := callEvents[event.CallID]
						raw.Guards = append(raw.Guards, call.Text)
						raw.Tools = append(raw.Tools, call.Tool)
						raw.Paths = append(raw.Paths, policy.Paths([]byte(call.Text))...)
						raw.Paths = append(raw.Paths, policy.RelativePaths(call.Text, paths)...)
					}
				}
				raw.Boundary = boundary
				raw.Observed = time.Now().UTC().Format(time.RFC3339Nano)
				if len(record.Events) > 0 {
					raw.SourceTime = record.Events[0].SourceTime
				}
				admitted = append(admitted, raw)
			}
			usage, _ := s.Query("SELECT value FROM meta WHERE key='body_bytes'")
			newBytes := int64(0)
			for _, raw := range admitted {
				newBytes += int64(len(storage.JSON(raw)))
			}
			if len(usage) > 0 && storage.Number(usage[0][0])+newBytes+int64(c.Delivery.MaxBytes)*2 > c.Storage.QuotaBytes {
				gap(s, source.ID, path, checkpoint.Offset, "quota_hold")
				failures = append(failures, errors.New("storage quota reached"))
				continue
			}
			current, err := config.Current(c)
			if err != nil {
				return err
			}
			currentSource, ok := current.Source(source.ID)
			if !ok || !currentSource.Collect {
				return errors.New("collection policy changed")
			}
			for _, raw := range admitted {
				if !policy.Eligible(s, current, raw) {
					return errors.New("collection policy changed")
				}
			}
			err = s.Transaction(func(tx *storage.Tx) error {
				for _, raw := range admitted {
					existing, e := tx.Query("SELECT body FROM raw WHERE id=?", raw.ID)
					if e != nil {
						return e
					}
					if len(existing) > 0 {
						var previous model.Raw
						if json.Unmarshal([]byte(existing[0][0]), &previous) != nil || !bytes.Equal(previous.Data, raw.Data) {
							return errors.New("raw occurrence conflict")
						}
						continue
					}
					if _, e := tx.Exec("INSERT INTO raw(id,source,object,generation,position,body,bytes) VALUES(?,?,?,?,?,?,?)", raw.ID, raw.Source, raw.Object, raw.Generation, raw.Position, storage.JSON(raw), len(raw.Data)); e != nil {
						return e
					}
				}
				for _, d := range denials {
					tx.Exec("INSERT OR IGNORE INTO barriers VALUES(?,?,?,?)", source.ID, path, page.Checkpoint.Generation, d.position)
					tx.Exec("INSERT OR IGNORE INTO coverage(source,object,position,reason) VALUES(?,?,?,?)", source.ID, path, d.position, d.reason)
				}
				denied := 0
				if deniedScope {
					denied = 1
				}
				if _, e := tx.Exec("INSERT INTO objects(source,path,checkpoint,seen,denied) VALUES(?,?,?,?,?) ON CONFLICT(source,path) DO UPDATE SET checkpoint=excluded.checkpoint,seen=excluded.seen,denied=MAX(objects.denied,excluded.denied)", source.ID, path, storage.JSON(page.Checkpoint), generation, denied); e != nil {
					return e
				}
				if !page.More {
					if _, e := tx.Exec("DELETE FROM pending_files WHERE source=? AND path=?", source.ID, path); e != nil {
						return e
					}
				}
				_, e := tx.Exec("INSERT INTO meta VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", "file_cursor:"+source.ID, path)
				return e
			})
			if err != nil {
				return err
			}
		}
		pending, _ = s.Query("SELECT COUNT(*) FROM traversal WHERE source=?", source.ID)
		if adapter.IsDocument() && len(pending) > 0 && pending[0][0] == "0" {
			missing, _ := s.Query("SELECT path,checkpoint FROM objects WHERE source=? AND seen<? AND denied=0", source.ID, generation)
			for _, row := range missing {
				var cp adapters.Checkpoint
				if json.Unmarshal([]byte(row[1]), &cp) != nil {
					return errors.New("corrupt checkpoint")
				}
				if cp.Removed || policy.PathDenied(c, row[0]) {
					continue
				}
				cp.Generation++
				cp.Removed = true
				raw := model.Raw{Source: source.ID, Object: row[0], Generation: cp.Generation, Format: adapter.Format(), Document: true, Removed: true, Paths: []string{row[0]}, Observed: time.Now().UTC().Format(time.RFC3339Nano)}
				raw.ID = identity.Of([]any{raw.Source, raw.Object, raw.Generation})
				if err := s.Transaction(func(tx *storage.Tx) error {
					if _, e := tx.Exec("INSERT OR IGNORE INTO raw(id,source,object,generation,position,body,bytes) VALUES(?,?,?,?,?,?,0)", raw.ID, raw.Source, raw.Object, raw.Generation, 0, storage.JSON(raw)); e != nil {
						return e
					}
					_, e := tx.Exec("UPDATE objects SET checkpoint=? WHERE source=? AND path=?", storage.JSON(cp), source.ID, row[0])
					return e
				}); err != nil {
					return err
				}
			}
		}
	}
	return errors.Join(failures...)
}
func eventDenied(c config.Config, event formats.Event, roots []string) bool {
	if policy.ToolDenied(c, event.Tool) || policy.TextDenied(c, event.Text) {
		return true
	}
	for _, path := range append(policy.Paths([]byte(event.Text)), policy.RelativePaths(event.Text, roots)...) {
		if policy.PathDenied(c, path) {
			return true
		}
	}
	return false
}
func within(path, root string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && (relative == "." || relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)))
}
