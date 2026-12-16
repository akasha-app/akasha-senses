package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"
)

func stableRead(path string) ([]byte, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	before, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() || before.Size() > 16<<20 {
		return nil, errors.New("unsupported file or file too large")
	}
	b, err := io.ReadAll(io.LimitReader(f, (16<<20)+1))
	if err != nil {
		return nil, err
	}
	after, err := f.Stat()
	if err != nil {
		return nil, err
	}
	current, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if len(b) > 16<<20 || !os.SameFile(before, current) || !os.SameFile(before, after) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return nil, errors.New("file changed during read")
	}
	if !utf8.Valid(b) {
		return nil, errors.New("invalid UTF-8")
	}
	return b, nil
}
func (a *App) gap(source, reason string) {
	a.State.Gaps = append(a.State.Gaps, Gap{Source: source, Reason: reason})
}
func (a *App) Collect() error {
	if err := a.refreshPolicy(); err != nil {
		return err
	}
	a.State.Gaps = nil
	for _, s := range a.Config.Sources {
		if a.pathDenied(s.Root) {
			continue
		}
		info, err := os.Lstat(s.Root)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			a.gap(s.ID, "root unavailable or unsupported")
			continue
		}
		visited := map[string]bool{}
		err = filepath.WalkDir(s.Root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if a.pathDenied(path) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			if d.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(path))
			if s.Kind == "markdown" && ext != ".md" || s.Kind != "markdown" && ext != ".jsonl" {
				return nil
			}
			rel, _ := filepath.Rel(s.Root, path)
			object := s.ID + ":" + rel
			visited[object] = true
			b, err := stableRead(path)
			if err != nil {
				a.gap(s.ID, "file unreadable, unstable or unsupported")
				return nil
			}
			if s.Kind == "markdown" {
				a.markdown(s, object, path, b)
			} else {
				a.session(s, object, path, b)
			}
			return nil
		})
		if err != nil {
			a.gap(s.ID, "enumeration incomplete")
		} else if s.Kind == "markdown" {
			for object, state := range a.State.Objects {
				if strings.HasPrefix(object, s.ID+":") && !visited[object] && state.Digest != "removed" {
					path := filepath.Join(s.Root, strings.TrimPrefix(object, s.ID+":"))
					if a.pathDenied(path) {
						continue
					}
					state.Revision++
					state.Digest = "removed"
					a.State.Objects[object] = state
					a.appendObservation(Observation{Source: s.ID, Object: object, Revision: state.Revision, Kind: "removed", Actor: "unknown", Paths: []string{path}})
				}
			}
		}
	}
	if err := a.save(); err != nil {
		return err
	}
	if len(a.State.Gaps) > 0 {
		return errors.New("collection incomplete; inspect status for coverage gaps")
	}
	return nil
}
func (a *App) markdown(s Source, object, path string, b []byte) {
	state := a.State.Objects[object]
	hash := digest(b)
	if state.Digest == hash {
		return
	}
	state.Revision++
	state.Digest = hash
	o := Observation{Source: s.ID, Object: object, Revision: state.Revision, Kind: "document", Actor: "unknown", Text: string(b), Paths: []string{path}}
	if !a.eligible(o) {
		state.Denied = true
		a.State.Objects[object] = state
		return
	}
	a.State.Objects[object] = state
	a.appendObservation(o)
}

type nativeRecord struct {
	Type        string          `json:"type"`
	Cwd         string          `json:"cwd"`
	SessionID   string          `json:"sessionId"`
	Message     json.RawMessage `json:"message"`
	Payload     json.RawMessage `json:"payload"`
	UUID        string          `json:"uuid"`
	ParentUUID  string          `json:"parentUuid"`
	Timestamp   string          `json:"timestamp"`
	IsSidechain bool            `json:"isSidechain"`
}
type nativeMessage struct {
	Type      string          `json:"type"`
	Role      string          `json:"role"`
	Content   json.RawMessage `json:"content"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	CallID    string          `json:"call_id"`
	Arguments json.RawMessage `json:"arguments"`
	Output    json.RawMessage `json:"output"`
	Input     json.RawMessage `json:"input"`
}
type block struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	ToolUseID string          `json:"tool_use_id"`
	Input     json.RawMessage `json:"input"`
	Content   json.RawMessage `json:"content"`
}
type candidate struct {
	Observation
	position string
}

func stringValue(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}
func policyPaths(raw json.RawMessage) []string {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return nil
	}
	var out []string
	var visit func(any)
	visit = func(v any) {
		switch x := v.(type) {
		case string:
			if filepath.IsAbs(x) {
				out = append(out, x)
			}
		case map[string]any:
			for _, v := range x {
				visit(v)
			}
		case []any:
			for _, v := range x {
				visit(v)
			}
		}
	}
	visit(value)
	return out
}
func (a *App) session(s Source, object, path string, b []byte) {
	end := bytes.LastIndexByte(b, '\n') + 1
	if end == 0 {
		a.gap(s.ID, "unfinished session tail")
		return
	}
	if end < len(b) {
		a.gap(s.ID, "unfinished session tail")
	}
	b = b[:end]
	state := a.State.Objects[object]
	lines := bytes.Split(bytes.TrimSuffix(b, []byte{'\n'}), []byte{'\n'})
	paths := []string{path}
	var sessionID, parentID, origin string
	var candidates []candidate
	for i, line := range lines {
		var r nativeRecord
		if json.Unmarshal(line, &r) != nil {
			a.gap(s.ID, "malformed session record")
			return
		}
		if r.Cwd != "" {
			paths = append(paths, r.Cwd)
		}
		if r.SessionID != "" {
			sessionID = r.SessionID
		}
		if s.Kind == "codex" && (r.Type == "session_meta" || r.Type == "turn_context") {
			var meta struct {
				Cwd        string          `json:"cwd"`
				ID         string          `json:"id"`
				Source     json.RawMessage `json:"source"`
				ForkedFrom string          `json:"forked_from_id"`
			}
			if json.Unmarshal(r.Payload, &meta) != nil {
				a.gap(s.ID, "malformed metadata")
				return
			}
			if meta.Cwd != "" {
				paths = append(paths, meta.Cwd)
			}
			if meta.ID != "" {
				sessionID = meta.ID
			}
			if len(meta.Source) > 0 {
				origin = stringValue(meta.Source)
			}
			if meta.ForkedFrom != "" {
				parentID = meta.ForkedFrom
			}
			continue
		}
		if s.Kind == "codex" && r.Type == "event_msg" {
			continue
		}
		if s.Kind == "claude" && (r.Type == "progress" || r.Type == "file-history-snapshot" || r.Type == "queue-operation" || r.Type == "system" || r.Type == "summary") {
			a.gap(s.ID, "unsupported Claude metadata or summary")
			continue
		}
		var m nativeMessage
		if s.Kind == "claude" && (r.Type == "user" || r.Type == "assistant") {
			if json.Unmarshal(r.Message, &m) != nil {
				a.gap(s.ID, "malformed message")
				return
			}
			m.Type = "message"
		} else if s.Kind == "codex" && r.Type == "response_item" {
			if json.Unmarshal(r.Payload, &m) != nil {
				a.gap(s.ID, "malformed response item")
				return
			}
		} else {
			a.gap(s.ID, "unsupported session record")
			continue
		}
		base := Observation{Source: s.ID, Object: object, Actor: "unknown", NativeID: sessionID, ParentID: parentID, SourceTime: r.Timestamp, Origin: origin}
		if r.UUID != "" {
			base.NativeID = r.UUID
		}
		if r.ParentUUID != "" {
			base.ParentID = r.ParentUUID
		}
		if r.IsSidechain {
			base.Origin = "sidechain"
		}
		add := func(o Observation, n int) {
			candidates = append(candidates, candidate{Observation: o, position: strconv.Itoa(i) + ":" + strconv.Itoa(n)})
		}
		switch m.Type {
		case "message":
			if s.Kind == "claude" && m.Role == "user" {
				base.Actor = "user-envelope"
			}
			if m.Role == "assistant" {
				base.Actor = "assistant"
			}
			var text string
			if json.Unmarshal(m.Content, &text) == nil {
				base.Kind = "message"
				base.Text = text
				add(base, 0)
				continue
			}
			var blocks []block
			if json.Unmarshal(m.Content, &blocks) != nil {
				a.gap(s.ID, "unsupported message content")
				continue
			}
			for n, x := range blocks {
				o := base
				switch x.Type {
				case "text", "input_text", "output_text":
					o.Kind = "message"
					o.Text = x.Text
				case "tool_use":
					o.Kind = "tool_call"
					o.Actor = "assistant"
					o.CallID = x.ID
					o.Tool = x.Name
					o.Text = string(x.Input)
					o.Paths = policyPaths(x.Input)
				case "tool_result":
					o.Kind = "tool_result"
					o.Actor = "tool"
					o.CallID = x.ToolUseID
					o.Text = stringValue(x.Content)
				default:
					a.gap(s.ID, "unsupported message block")
					continue
				}
				add(o, n)
			}
		case "function_call", "custom_tool_call":
			base.Kind = "tool_call"
			base.Actor = "assistant"
			base.CallID = m.CallID
			base.Tool = m.Name
			if m.Type == "custom_tool_call" {
				base.Text = stringValue(m.Input)
			} else {
				base.Text = stringValue(m.Arguments)
			}
			base.Paths = policyPaths([]byte(base.Text))
			add(base, 0)
		case "function_call_output", "custom_tool_call_output":
			base.Kind = "tool_result"
			base.Actor = "tool"
			base.CallID = m.CallID
			base.Text = stringValue(m.Output)
			add(base, 0)
		default:
			a.gap(s.ID, "unsupported response item")
		}
	}
	knownCwd := len(paths) > 1
	denied := state.Denied
	if len(a.Config.ExcludePaths) > 0 && !knownCwd {
		denied = true
		a.gap(s.ID, "session location unknown")
	}
	for _, p := range paths {
		if a.pathDenied(p) {
			denied = true
		}
	}
	if denied {
		state.Denied = true
		a.State.Objects[object] = state
		return
	}
	// Event fingerprints detect prefix rewrites while preserving old observations.
	previous := a.State.Objects[object+":prefix"]
	if previous.Revision > len(b) || previous.Revision > 0 && previous.Digest != digest(b[:previous.Revision]) {
		state.Revision++
		a.gap(s.ID, "session continuity changed")
	}
	calls := map[string]Observation{}
	for _, c := range candidates {
		if c.Kind == "tool_call" {
			o := c.Observation
			o.LocationKnown = knownCwd
			o.Paths = append(o.Paths, paths...)
			calls[c.CallID] = o
		}
	}
	for _, c := range candidates {
		o := c.Observation
		o.LocationKnown = knownCwd
		o.Position = c.position
		o.Paths = append(o.Paths, paths...)
		o.Revision = state.Revision + 1
		if o.Kind == "tool_result" {
			call, ok := calls[o.CallID]
			if !ok {
				a.gap(s.ID, "unmatched tool result held")
				continue
			}
			o.Tool = call.Tool
			o.GuardText = call.Text
			o.Paths = append(o.Paths, call.Paths...)
			if !a.eligible(call) {
				continue
			}
		}
		key := fmt.Sprintf("%s:event:%d:%s", object, state.Revision, c.position)
		fingerprint := digest([]byte(o.Kind + o.Text + o.CallID))
		if old, ok := a.State.Objects[key]; ok {
			if old.Digest != fingerprint {
				a.gap(s.ID, "event identity conflict")
			}
			continue
		}
		a.State.Objects[key] = ObjectState{Digest: fingerprint}
		if a.eligible(o) {
			a.appendObservation(o)
		}
	}
	a.State.Objects[object] = state
	a.State.Objects[object+":prefix"] = ObjectState{Digest: digest(b), Revision: len(b)}
}
