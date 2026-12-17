package feed

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/akasha-app/akasha-senses/internal/config"
	"github.com/akasha-app/akasha-senses/internal/sessions"
)

type stream struct {
	Offset int64
	Head   string
	State  streamState
}

type streamState struct {
	Location string         `json:"location,omitempty"`
	Calls    sessions.Calls `json:"calls,omitempty"`
}

// maxCalls bounds the remembered tool names; a result that refers to an older
// call is reported without its tool name.
const maxCalls = 4096

func (r *run) sessions() error {
	if info, err := os.Stat(r.src.Root); err != nil || !info.IsDir() {
		return sourceError(ErrUnreadable)
	}
	rows, err := r.tx.Query("SELECT entity,offset,head,state FROM streams WHERE source=?", r.src.ID)
	if err != nil {
		return err
	}
	known := map[string]*stream{}
	for _, row := range rows {
		s := &stream{Offset: parseInt(row[1]), Head: row[2]}
		json.Unmarshal([]byte(row[3]), &s.State)
		known[row[0]] = s
	}
	seen := map[string]bool{}
	complete := true
	walkErr := walk(r.src.Root, func(string) bool { return false }, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == r.src.Root {
				return err
			}
			r.note(ErrUnreadable)
			complete = false
			if d != nil && d.IsDir() {
				rel, _ := filepath.Rel(r.src.Root, path)
				if err := r.pendingStream(pendingDir(rel), known[pendingDir(rel)]); err != nil {
					return err
				}
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || filepath.Ext(path) != ".jsonl" {
			return nil
		}
		rel, _ := filepath.Rel(r.src.Root, path)
		seen[rel] = true
		prev := known[rel]
		if prev == nil && underPendingDir(known, rel) {
			prev = &stream{Offset: -1}
		}
		return r.session(path, rel, prev)
	})
	if walkErr != nil {
		return sourceError(ErrUnreadable)
	}
	// A partial walk cannot tell a removed session from an unreadable one.
	if !complete {
		return nil
	}
	for entity := range known {
		if !seen[entity] {
			if _, err := r.tx.Exec("DELETE FROM streams WHERE source=? AND entity=?", r.src.ID, entity); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *run) session(path, entity string, prev *stream) error {
	f, err := os.Open(path)
	if err != nil {
		r.note(ErrUnreadable)
		return r.pendingStream(entity, prev)
	}
	defer f.Close()
	reader := bufio.NewReaderSize(f, 64<<10)
	first, _, _, firstOK := readLine(reader)
	head := ""
	if firstOK {
		head = digest(first)
	}
	quiet := r.quiet
	if prev != nil && prev.Offset < 0 {
		quiet, prev = true, nil
	}
	s := stream{Head: head, State: streamState{Calls: sessions.Calls{}}}
	if prev != nil && (prev.Head == "" || prev.Head == head) && prev.Offset <= fileSize(f) {
		s.Offset = prev.Offset
		if prev.State.Calls != nil {
			s.State = prev.State
		}
		s.State.Location = prev.State.Location
	} else if prev != nil {
		// The file was rewritten rather than appended to; its old entries
		// were already reported, so take the new content as the baseline.
		quiet = true
	}
	if _, err := f.Seek(s.Offset, io.SeekStart); err != nil {
		r.note(ErrUnreadable)
		return nil
	}
	reader.Reset(f)
	var pending []sessions.Entry
	size := 0
	flush := func() error {
		if len(pending) > 0 {
			err := r.record(Change{
				ID:       newID(),
				Entity:   entity,
				Change:   Appended,
				Location: s.State.Location,
				Entries:  pending,
			})
			if err != nil {
				return err
			}
		}
		pending, size = nil, 0
		return nil
	}
	for {
		line, n, tooLarge, ok := readLine(reader)
		if !ok {
			break
		}
		s.Offset += int64(n)
		if tooLarge {
			r.note(ErrTooLarge)
		} else {
			decoded := sessions.Decode(r.src.Kind, line, s.State.Calls)
			if decoded.Location != "" && decoded.Location != s.State.Location {
				// One change carries one location, so entries recorded elsewhere
				// stay separately excludable.
				if err := flush(); err != nil {
					return err
				}
				s.State.Location = decoded.Location
			}
			if !quiet {
				for _, entry := range decoded.Entries {
					if kept, ok := r.keepEntry(entry, s.State.Location); ok {
						pending = append(pending, kept)
						size += len(kept.Text)
					}
				}
			}
		}
		if len(pending) >= maxChunkEntries || size >= 4*r.engine.Config.MaxTextBytes {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	if err := flush(); err != nil {
		return err
	}
	if len(s.State.Calls) > maxCalls {
		s.State.Calls = sessions.Calls{}
	}
	state, _ := json.Marshal(s.State)
	_, err = r.tx.Exec("INSERT INTO streams(source,entity,offset,head,state) VALUES(?,?,?,?,?) ON CONFLICT(source,entity) DO UPDATE SET offset=excluded.offset,head=excluded.head,state=excluded.state", r.src.ID, entity, s.Offset, s.Head, string(state))
	return err
}

func (r *run) keepEntry(e sessions.Entry, location string) (sessions.Entry, bool) {
	if !r.src.Reports(e.Type) || (location != "" && r.excludesPlace(location)) || excludedEntry(r.engine.Config.Exclude, e) {
		return e, false
	}
	e.Text, e.Truncated = truncate(e.Text, r.engine.Config.MaxTextBytes)
	return e, true
}

// readLine returns one complete line and the bytes it occupies. An unfinished
// last line is left for the next run, because the writer may still be
// appending to it.
func readLine(reader *bufio.Reader) (line []byte, n int, tooLarge bool, ok bool) {
	for {
		chunk, err := reader.ReadSlice('\n')
		n += len(chunk)
		if !tooLarge && len(line)+len(chunk) <= maxSourceBytes {
			line = append(line, chunk...)
		} else {
			tooLarge, line = true, nil
		}
		if err == nil {
			return line, n, tooLarge, true
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return nil, 0, false, false
		}
	}
}

func fileSize(f *os.File) int64 {
	info, err := f.Stat()
	if err != nil {
		return 0
	}
	return info.Size()
}

func parseInt(text string) int64 {
	n, _ := strconv.ParseInt(text, 10, 64)
	return n
}

// excludedEntry treats a result whose tool is unknown as possibly excluded,
// because its call may lie outside what Senses still remembers.
func excludedEntry(ex config.Exclude, e sessions.Entry) bool {
	if e.Tool != "" && ex.ExcludesTool(e.Tool) {
		return true
	}
	if e.Tool == "" && e.Type == sessions.TypeToolResult && len(ex.Tools) > 0 {
		return true
	}
	return ex.ExcludesText(e.Text)
}

// pendingStream marks a session or directory the quiet first run could not
// read with a negative offset, so its earlier entries are not reported once it
// can be read.
func (r *run) pendingStream(entity string, prev *stream) error {
	if !r.quiet || prev != nil {
		return nil
	}
	_, err := r.tx.Exec("INSERT INTO streams(source,entity,offset,head,state) VALUES(?,?,-1,'','{}')", r.src.ID, entity)
	return err
}
