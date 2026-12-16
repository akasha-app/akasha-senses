package adapters

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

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
	UserActor string          `json:"-"`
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

func textualResult(raw json.RawMessage) (string, bool) {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text, false
	}
	var blocks []block
	if json.Unmarshal(raw, &blocks) != nil {
		return "", true
	}
	var texts []string
	omitted := false
	for _, b := range blocks {
		if b.Type == "text" || b.Type == "input_text" || b.Type == "output_text" {
			texts = append(texts, b.Text)
		} else {
			omitted = true
		}
	}
	return strings.Join(texts, "\n"), omitted
}

type sessionInfo struct {
	Paths                       []string
	SessionID, ParentID, Origin string
	InvalidLocation             bool
}
type decodedRecord struct {
	Message       nativeMessage
	Skip          bool
	Omission, Gap string
	Fatal         bool
}
type sessionDecoder func(nativeRecord, *sessionInfo) decodedRecord
type sessionAdapter struct{}

func (sessionAdapter) Traits() Traits { return Traits{RequiresLocation: true} }

func (sessionAdapter) Extension() string                          { return ".jsonl" }
func (sessionAdapter) Complete(*Context, Source, map[string]bool) {}

func (a *Context) session(s Source, object, path string, b []byte, decode sessionDecoder, inherit bool) {
	if len(b) == 0 {
		state := a.State.Objects[object]
		if len(state.LineHashes) > 0 || a.State.Objects[object+":prefix"].Revision > 0 {
			state.Revision++
			state.LineHashes = nil
			a.State.Objects[object] = state
			a.State.Objects[object+":prefix"] = ObjectState{}
			a.gap(s.ID, "session truncated to empty")
		}
		return
	}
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
	lineHashes := make([]string, len(lines))
	for i, line := range lines {
		lineHashes[i] = digest(line)
	}
	unchanged := 0
	for unchanged < len(state.LineHashes) && unchanged < len(lineHashes) && state.LineHashes[unchanged] == lineHashes[unchanged] {
		unchanged++
	}
	rewritten := len(state.LineHashes) > unchanged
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
			if filepath.IsAbs(r.Cwd) {
				paths = append(paths, r.Cwd)
			} else {
				a.gap(s.ID, "session location invalid")
				state.Denied = true
			}
		}
		if r.SessionID != "" {
			sessionID = r.SessionID
		}
		info := sessionInfo{Paths: paths, SessionID: sessionID, ParentID: parentID, Origin: origin}
		decoded := decode(r, &info)
		paths, sessionID, parentID, origin = info.Paths, info.SessionID, info.ParentID, info.Origin
		if info.InvalidLocation {
			a.gap(s.ID, "session location invalid")
			state.Denied = true
		}
		if decoded.Omission != "" {
			a.State.Omissions[s.ID+":"+decoded.Omission]++
		}
		if decoded.Gap != "" {
			a.gap(s.ID, decoded.Gap)
			if decoded.Fatal {
				return
			}
			continue
		}
		if decoded.Skip {
			continue
		}
		m := decoded.Message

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
		case "reasoning":
			a.State.Omissions[s.ID+":private_reasoning"]++
			continue
		case "message":
			if m.Role == "user" && m.UserActor != "" {
				base.Actor = m.UserActor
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
				case "thinking", "redacted_thinking":
					a.State.Omissions[s.ID+":private_reasoning"]++
					continue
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
					var omitted bool
					o.Text, omitted = textualResult(x.Content)
					if omitted {
						a.gap(s.ID, "unsupported tool result payload")
					}
					if o.Text == "" && omitted {
						continue
					}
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
	if rewritten || previous.Revision > len(b) || previous.Revision > 0 && previous.Digest != digest(b[:previous.Revision]) {
		state.Revision++
		a.gap(s.ID, "session continuity changed")
	}
	calls := map[string]Observation{}
	ambiguousCalls := map[string]bool{}
	for _, c := range candidates {
		if c.Kind == "tool_call" {
			o := c.Observation
			o.Paths = append(o.Paths, relativePolicyPaths(o.Text, paths[1:])...)
			o.LocationKnown = knownCwd
			o.Paths = append(o.Paths, paths...)
			if c.CallID == "" {
				a.gap(s.ID, "call identity unknown")
				continue
			}
			if _, ok := calls[c.CallID]; ok {
				ambiguousCalls[c.CallID] = true
			}
			calls[c.CallID] = o
		}
	}
	for _, c := range candidates {
		o := c.Observation
		lineIndex, _ := strconv.Atoi(strings.Split(c.position, ":")[0])
		if rewritten && lineIndex < unchanged {
			key := fmt.Sprintf("%s:event:%d:%s", object, state.Revision, c.position)
			a.State.Objects[key] = ObjectState{Digest: digest([]byte(o.Kind + o.Text + o.CallID))}
			continue
		}
		o.LocationKnown = knownCwd
		o.Position = c.position
		o.Paths = append(o.Paths, paths...)
		if o.Kind == "tool_call" {
			o.Paths = append(o.Paths, relativePolicyPaths(o.Text, paths[1:])...)
		}
		o.Revision = state.Revision + 1
		if o.Kind == "tool_result" {
			call, ok := calls[o.CallID]
			if !ok || ambiguousCalls[o.CallID] {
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
			if inherit && o.NativeID != "" && o.Origin == "sidechain" {
				for _, old := range a.State.Observations {
					if old.Object != o.Object && old.NativeID == o.NativeID && old.Kind == o.Kind && old.Text == o.Text {
						o.Inherited = true
						break
					}
				}
			}
			a.appendObservation(o)
		}
	}
	state.LineHashes = lineHashes
	a.State.Objects[object] = state
	a.State.Objects[object+":prefix"] = ObjectState{Digest: digest(b), Revision: len(b)}
}
