// Package sessions decodes native Claude Code and Codex session log lines
// into the entries Senses reports.
package sessions

import (
	"encoding/json"
	"strings"
)

const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool"

	TypeMessage    = "message"
	TypeToolCall   = "tool_call"
	TypeToolResult = "tool_result"
)

type Entry struct {
	Role      string `json:"role"`
	Type      string `json:"type"`
	Time      string `json:"time,omitempty"`
	Tool      string `json:"tool,omitempty"`
	Text      string `json:"text"`
	Truncated bool   `json:"truncated,omitempty"`
}

// Line is what one native line contributes. Location is the working directory
// the line records, if any.
type Line struct {
	Entries  []Entry
	Location string
}

// Calls maps tool call IDs to tool names, so a result names the tool that
// produced it even when the native result record does not.
type Calls map[string]string

// Decode returns nothing for records it does not recognize: native formats
// grow new record types, and an unknown one must not stop the session.
func Decode(kind string, data []byte, calls Calls) Line {
	switch kind {
	case "claude":
		return decodeClaude(data, calls)
	case "codex":
		return decodeCodex(data, calls)
	}
	return Line{}
}

type claudeRecord struct {
	Type      string `json:"type"`
	Cwd       string `json:"cwd"`
	Timestamp string `json:"timestamp"`
	IsMeta    bool   `json:"isMeta"`
	Message   struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type claudeBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
}

func decodeClaude(data []byte, calls Calls) Line {
	var r claudeRecord
	if json.Unmarshal(data, &r) != nil {
		return Line{}
	}
	line := Line{Location: r.Cwd}
	if (r.Type != "user" && r.Type != "assistant") || r.IsMeta {
		return line
	}
	role := RoleUser
	if r.Message.Role == "assistant" {
		role = RoleAssistant
	}
	var text string
	if json.Unmarshal(r.Message.Content, &text) == nil {
		if text != "" {
			line.Entries = append(line.Entries, Entry{Role: role, Type: TypeMessage, Time: r.Timestamp, Text: text})
		}
		return line
	}
	var blocks []claudeBlock
	if json.Unmarshal(r.Message.Content, &blocks) != nil {
		return line
	}
	for _, b := range blocks {
		switch b.Type {
		case "text":
			if b.Text != "" {
				line.Entries = append(line.Entries, Entry{Role: role, Type: TypeMessage, Time: r.Timestamp, Text: b.Text})
			}
		case "tool_use":
			calls[b.ID] = b.Name
			line.Entries = append(line.Entries, Entry{Role: RoleAssistant, Type: TypeToolCall, Time: r.Timestamp, Tool: b.Name, Text: string(b.Input)})
		case "tool_result":
			line.Entries = append(line.Entries, Entry{Role: RoleTool, Type: TypeToolResult, Time: r.Timestamp, Tool: calls[b.ToolUseID], Text: contentText(b.Content)})
		}
	}
	return line
}

type codexRecord struct {
	Timestamp string `json:"timestamp"`
	Type      string `json:"type"`
	Payload   struct {
		Type      string          `json:"type"`
		Cwd       string          `json:"cwd"`
		Role      string          `json:"role"`
		Content   json.RawMessage `json:"content"`
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
		Input     json.RawMessage `json:"input"`
		Output    json.RawMessage `json:"output"`
		CallID    string          `json:"call_id"`
	} `json:"payload"`
}

// Codex injects host context as user messages; these are instructions to the
// agent, not something the person said.
var codexHostPrefixes = []string{"<environment_context>", "<user_instructions>", "# AGENTS.md instructions"}

func decodeCodex(data []byte, calls Calls) Line {
	var r codexRecord
	if json.Unmarshal(data, &r) != nil {
		return Line{}
	}
	p := r.Payload
	switch r.Type {
	case "session_meta", "turn_context":
		return Line{Location: p.Cwd}
	case "response_item":
	default:
		return Line{}
	}
	var line Line
	switch p.Type {
	case "message":
		var role string
		switch p.Role {
		case "user":
			role = RoleUser
		case "assistant":
			role = RoleAssistant
		default:
			return line
		}
		text := contentText(p.Content)
		if text == "" {
			return line
		}
		for _, prefix := range codexHostPrefixes {
			if strings.HasPrefix(strings.TrimSpace(text), prefix) {
				return line
			}
		}
		line.Entries = append(line.Entries, Entry{Role: role, Type: TypeMessage, Time: r.Timestamp, Text: text})
	case "function_call", "custom_tool_call":
		calls[p.CallID] = p.Name
		input := p.Arguments
		if p.Type == "custom_tool_call" {
			input = p.Input
		}
		line.Entries = append(line.Entries, Entry{Role: RoleAssistant, Type: TypeToolCall, Time: r.Timestamp, Tool: p.Name, Text: scalar(input)})
	case "function_call_output", "custom_tool_call_output":
		line.Entries = append(line.Entries, Entry{Role: RoleTool, Type: TypeToolResult, Time: r.Timestamp, Tool: calls[p.CallID], Text: contentText(p.Output)})
	}
	return line
}

func scalar(data json.RawMessage) string {
	var text string
	if json.Unmarshal(data, &text) == nil {
		return text
	}
	return string(data)
}

// contentText accepts a string or a list of text blocks, the two shapes both
// formats use for message and tool output content.
func contentText(data json.RawMessage) string {
	var text string
	if json.Unmarshal(data, &text) == nil {
		return text
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(data, &blocks) != nil {
		var output struct {
			Output string `json:"output"`
		}
		if json.Unmarshal(data, &output) == nil && output.Output != "" {
			return output.Output
		}
		return string(data)
	}
	var texts []string
	for _, b := range blocks {
		if b.Text != "" {
			texts = append(texts, b.Text)
		}
	}
	return strings.Join(texts, "\n")
}
