package formats

import (
	"encoding/json"
	"errors"
	"strings"
)

type Event struct {
	Kind, Actor, Text, CallID, ParentID, NativeID, Tool, Selector, SourceTime string
	Private                                                                   bool
}
type Record struct {
	Events   []Event
	Paths    []string
	Complete bool
	Omit     string
}
type envelope struct {
	Type, Cwd, UUID, ParentUUID, SessionID, Timestamp string
	Message, Payload                                  json.RawMessage
	IsSidechain                                       bool `json:"isSidechain"`
}
type message struct {
	Type, Role, ID, Name, CallID      string
	Content, Input, Arguments, Output json.RawMessage
}
type block struct {
	Type, Text, ID, Name, ToolUseID string
	Input, Content                  json.RawMessage
}

func scalar(data json.RawMessage) string {
	var text string
	if json.Unmarshal(data, &text) == nil {
		return text
	}
	return string(data)
}
func toolText(data json.RawMessage) (string, error) {
	var text string
	if json.Unmarshal(data, &text) == nil {
		return text, nil
	}
	var blocks []struct{ Type, Text string }
	if json.Unmarshal(data, &blocks) != nil {
		return "", errors.New("unsupported tool result")
	}
	var texts []string
	for _, b := range blocks {
		if b.Type != "text" && b.Type != "input_text" && b.Type != "output_text" {
			return "", errors.New("unsupported tool result")
		}
		texts = append(texts, b.Text)
	}
	return strings.Join(texts, "\n"), nil
}
func decodeNative(kind string, data []byte) (Record, error) {
	var r envelope
	if json.Unmarshal(data, &r) != nil {
		return Record{}, errors.New("malformed native record")
	}
	result := Record{}
	if r.Cwd != "" {
		result.Paths = append(result.Paths, r.Cwd)
	}
	var m message
	selector := "/message"
	if kind == "codex" {
		selector = "/payload"
		switch r.Type {
		case "session_meta", "turn_context":
			var meta struct{ Cwd string }
			if json.Unmarshal(r.Payload, &meta) != nil {
				return result, errors.New("malformed metadata")
			}
			if meta.Cwd != "" {
				result.Paths = append(result.Paths, meta.Cwd)
			}
			return result, nil
		case "event_msg":
			var event struct{ Type string }
			json.Unmarshal(r.Payload, &event)
			result.Complete = event.Type == "task_complete" || event.Type == "turn_complete"
			return result, nil
		case "world_state", "token_usage_record":
			return result, nil
		case "response_item":
			if json.Unmarshal(r.Payload, &m) != nil {
				return result, errors.New("malformed response item")
			}
		default:
			return result, errors.New("unsupported native record")
		}
	} else if kind == "claude" {
		if claudeMetadata[r.Type] {
			return result, nil
		}
		if r.Type != "user" && r.Type != "assistant" {
			return result, errors.New("unsupported native record")
		}
		if json.Unmarshal(r.Message, &m) != nil {
			return result, errors.New("malformed message")
		}
		m.Type = "message"
	} else {
		return result, errors.New("unsupported format")
	}
	base := Event{Actor: "unknown", NativeID: r.UUID, ParentID: r.ParentUUID, SourceTime: r.Timestamp, Selector: selector}
	if m.Type == "reasoning" {
		result.Omit = "private_reasoning"
		return result, nil
	}
	if m.Type == "message" {
		if m.Role == "developer" || m.Role == "system" {
			result.Omit = "host_instruction"
			return result, nil
		}
		if m.Role == "assistant" {
			base.Actor = "assistant"
		} else if m.Role == "user" {
			base.Actor = "user-envelope"
		}
		var text string
		if json.Unmarshal(m.Content, &text) == nil {
			base.Kind = "message"
			base.Text = text
			base.Selector += "/content"
			result.Events = append(result.Events, base)
			return result, nil
		}
		var rawBlocks []json.RawMessage
		if json.Unmarshal(m.Content, &rawBlocks) != nil {
			return result, errors.New("unsupported message content")
		}
		for i, raw := range rawBlocks {
			var b block
			if json.Unmarshal(raw, &b) != nil {
				return result, errors.New("malformed block")
			}
			// Native snake_case call references are decoded explicitly.
			var fields map[string]json.RawMessage
			json.Unmarshal(raw, &fields)
			json.Unmarshal(fields["tool_use_id"], &b.ToolUseID)
			e := base
			e.Selector += "/content/" + index(i)
			switch b.Type {
			case "thinking", "redacted_thinking":
				result.Omit = "private_reasoning_compound"
				// Retain call identities so omitted calls do not strand their results.
				continue
			case "text", "input_text", "output_text":
				e.Kind = "message"
				e.Text = b.Text
			case "tool_use":
				e.Kind = "tool_call"
				e.Actor = "assistant"
				e.Tool = b.Name
				e.CallID = b.ID
				e.Text = string(b.Input)
			case "tool_result":
				e.Kind = "tool_result"
				e.Actor = "tool"
				e.CallID = b.ToolUseID
				var err error
				e.Text, err = toolText(b.Content)
				if err != nil {
					return result, err
				}
			default:
				return result, errors.New("unsupported message block")
			}
			result.Events = append(result.Events, e)
		}
		return result, nil
	}
	var fields map[string]json.RawMessage
	json.Unmarshal(r.Payload, &fields)
	json.Unmarshal(fields["call_id"], &m.CallID)
	base.CallID = m.CallID
	switch m.Type {
	case "function_call", "custom_tool_call":
		base.Kind = "tool_call"
		base.Actor = "assistant"
		base.Tool = m.Name
		if m.Type == "custom_tool_call" {
			base.Text = scalar(m.Input)
		} else {
			base.Text = scalar(m.Arguments)
		}
	case "function_call_output", "custom_tool_call_output":
		base.Kind = "tool_result"
		base.Actor = "tool"
		base.Text = scalar(m.Output)
	default:
		return result, errors.New("unsupported response item")
	}
	result.Events = append(result.Events, base)
	return result, nil
}

func index(n int) string {
	if n == 0 {
		return "0"
	}
	var digits [20]byte
	i := len(digits)
	for n > 0 {
		i--
		digits[i] = byte(n%10) + '0'
		n /= 10
	}
	return string(digits[i:])
}

var claudeMetadata = map[string]bool{"system": true, "progress": true, "file-history-snapshot": true, "file-history-delta": true, "queue-operation": true, "custom-title": true, "ai-title": true, "agent-name": true, "mode": true, "permission-mode": true, "session-owner": true, "data-flow-records": true, "atis-latch": true, "last-prompt": true, "api-request-shape": true, "api-request-blob": true, "api-request": true, "bridge-session": true, "tools-used": true, "pr-link": true, "derived-from": true, "cost-state": true, "api-request-route": true, "fragment_summary": true}
