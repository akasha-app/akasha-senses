package sessions

import (
	"reflect"
	"testing"
)

func TestClaudeMessagesToolCallsAndResultsBecomeEntries(t *testing.T) {
	calls := Calls{}
	lines := []string{
		`{"type":"user","cwd":"/studio","timestamp":"t1","message":{"role":"user","content":"Use matte coating for PX-17."}}`,
		`{"type":"assistant","cwd":"/studio","timestamp":"t2","message":{"role":"assistant","content":[{"type":"thinking","thinking":"private"},{"type":"text","text":"Noted."},{"type":"tool_use","id":"c1","name":"Bash","input":{"command":"ls"}}]}}`,
		`{"type":"user","cwd":"/studio","timestamp":"t3","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"c1","content":[{"type":"text","text":"proofs.md"}]}]}}`,
	}
	var got []Entry
	for _, l := range lines {
		line := Decode("claude", []byte(l), calls)
		if line.Location != "/studio" {
			t.Fatalf("location not decoded from %s", l)
		}
		got = append(got, line.Entries...)
	}
	want := []Entry{
		{Role: RoleUser, Type: TypeMessage, Time: "t1", Text: "Use matte coating for PX-17."},
		{Role: RoleAssistant, Type: TypeMessage, Time: "t2", Text: "Noted."},
		{Role: RoleAssistant, Type: TypeToolCall, Time: "t2", Tool: "Bash", Text: `{"command":"ls"}`},
		{Role: RoleTool, Type: TypeToolResult, Time: "t3", Tool: "Bash", Text: "proofs.md"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestClaudeMetadataAndInjectedRecordsAreNotEntries(t *testing.T) {
	for _, l := range []string{
		`{"type":"summary","summary":"x"}`,
		`{"type":"user","isMeta":true,"message":{"role":"user","content":"Caveat: injected"}}`,
		`{"type":"file-history-snapshot"}`,
		`not json`,
	} {
		if line := Decode("claude", []byte(l), Calls{}); len(line.Entries) != 0 {
			t.Errorf("%s produced entries %+v", l, line.Entries)
		}
	}
}

func TestCodexEntriesSkipReasoningAndHostInstructions(t *testing.T) {
	calls := Calls{}
	lines := []string{
		`{"timestamp":"t0","type":"session_meta","payload":{"cwd":"/studio"}}`,
		`{"timestamp":"t1","type":"response_item","payload":{"type":"message","role":"developer","content":[{"type":"input_text","text":"system rules"}]}}`,
		`{"timestamp":"t1","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"<environment_context>cwd</environment_context>"}]}}`,
		`{"timestamp":"t2","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Pickup moved to Thursday."}]}}`,
		`{"timestamp":"t3","type":"response_item","payload":{"type":"reasoning","summary":[]}}`,
		`{"timestamp":"t4","type":"response_item","payload":{"type":"function_call","name":"shell","arguments":"{\"cmd\":\"date\"}","call_id":"k"}}`,
		`{"timestamp":"t5","type":"response_item","payload":{"type":"function_call_output","call_id":"k","output":"Thu"}}`,
		`{"timestamp":"t6","type":"event_msg","payload":{"type":"token_count"}}`,
	}
	var got []Entry
	location := ""
	for _, l := range lines {
		line := Decode("codex", []byte(l), calls)
		if line.Location != "" {
			location = line.Location
		}
		got = append(got, line.Entries...)
	}
	want := []Entry{
		{Role: RoleUser, Type: TypeMessage, Time: "t2", Text: "Pickup moved to Thursday."},
		{Role: RoleAssistant, Type: TypeToolCall, Time: "t4", Tool: "shell", Text: `{"cmd":"date"}`},
		{Role: RoleTool, Type: TypeToolResult, Time: "t5", Tool: "shell", Text: "Thu"},
	}
	if location != "/studio" || !reflect.DeepEqual(got, want) {
		t.Fatalf("location %q entries %+v", location, got)
	}
}
