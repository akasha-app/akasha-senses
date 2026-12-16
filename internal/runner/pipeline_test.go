package runner

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/akasha-app/akasha-senses/internal/config"
	"github.com/akasha-app/akasha-senses/internal/llm"
	"github.com/akasha-app/akasha-senses/internal/model"
)

type classifier struct {
	mu       sync.Mutex
	requests []model.Request
	invalid  bool
}

func (c *classifier) Infer(_ context.Context, request model.Request) (llm.Response, error) {
	c.mu.Lock()
	c.requests = append(c.requests, request)
	c.mu.Unlock()
	response := model.Response{Version: 2}
	for _, document := range request.Documents {
		result := model.DocumentResult{ID: document.ID}
		for _, target := range document.Targets {
			decision := model.Decision{Target: target, Decision: "drop", Support: []string{}, Reason: "routine"}
			for _, block := range document.Blocks {
				if block.ID == target && strings.Contains(block.Text, "Use white") {
					decision.Decision = "keep"
					decision.Reason = "material_change"
					for _, other := range document.Blocks {
						if other.ID != target && strings.Contains(other.Text, "exhibition") {
							decision.Support = append(decision.Support, other.ID)
							break
						}
					}
				}
			}
			result.Decisions = append(result.Decisions, decision)
		}
		if c.invalid {
			result.Decisions = nil
		}
		response.Documents = append(response.Documents, result)
	}
	data, _ := json.Marshal(response)
	return llm.Response{Data: data}, nil
}

func fixture(t *testing.T, provider llm.Provider) (*Runtime, config.Config, string, string) {
	t.Helper()
	root := t.TempDir()
	input := filepath.Join(root, "input")
	if err := os.Mkdir(input, 0700); err != nil {
		t.Fatal(err)
	}
	c := config.Default()
	c.Storage.QuotaBytes = 64 << 20
	c.Delivery.InstanceID = "test-destination"
	c.Sources = []config.Source{{ID: "work", Kind: "codex", Root: input, Collect: true, Normalize: true, Screen: true, Deliver: true}}
	c.Screening.Default = "model"
	r, err := Open(filepath.Join(root, "data"), c, provider)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r, c, input, filepath.Join(root, "data")
}

func writeConversation(t *testing.T, input string) {
	t.Helper()
	records := []any{
		map[string]any{"type": "session_meta", "payload": map[string]any{"id": "test", "cwd": input}},
		map[string]any{"type": "response_item", "payload": map[string]any{"type": "message", "role": "developer", "content": []any{map[string]any{"type": "input_text", "text": "HOST-PRIVATE-INSTRUCTION"}}}},
		map[string]any{"type": "response_item", "payload": map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": "For the winter exhibition we can use blue or white paper."}}}},
		map[string]any{"type": "response_item", "payload": map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": "Use white for this one."}}}},
		map[string]any{"type": "response_item", "payload": map[string]any{"type": "message", "role": "assistant", "content": []any{map[string]any{"type": "output_text", "text": "Understood."}}}},
		map[string]any{"type": "event_msg", "payload": map[string]any{"type": "task_complete"}},
	}
	var b strings.Builder
	for _, record := range records {
		data, _ := json.Marshal(record)
		b.Write(data)
		b.WriteByte('\n')
	}
	if err := os.WriteFile(filepath.Join(input, "session.jsonl"), []byte(b.String()), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestContextualOwnedScreeningAndRestart(t *testing.T) {
	provider := &classifier{}
	r, c, input, root := fixture(t, provider)
	writeConversation(t, input)
	if err := r.Collect(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := r.Normalize(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := r.Screen(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if len(provider.requests) != 1 || len(provider.requests[0].Documents) != 1 {
		t.Fatalf("expected one contextual batch, got %#v", provider.requests)
	}
	text, _ := json.Marshal(provider.requests)
	if strings.Contains(string(text), "HOST-PRIVATE") || !strings.Contains(string(text), "exhibition") {
		t.Fatal("host instructions leaked or antecedent lost")
	}
	if err := r.Export(context.Background()); err != nil {
		t.Fatal(err)
	}
	publications, err := r.Publications()
	if err != nil || len(publications) != 1 {
		t.Fatalf("publications %v %v", publications, err)
	}
	markdown, err := os.ReadFile(publications[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(markdown), "Use white") || !strings.Contains(string(markdown), "exhibition") {
		t.Fatal("export lost target/support")
	}
	if strings.Contains(string(markdown), "Understood") {
		t.Fatal("dropped acknowledgment was exported")
	}
	r.Close()
	again, err := Open(root, c, provider)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if err := again.Collect(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := again.Normalize(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := again.Screen(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if len(provider.requests) != 1 {
		t.Fatal("restart reclassified completed inputs")
	}
	if err := again.Export(context.Background()); err != nil {
		t.Fatal(err)
	}
	publications, _ = again.Publications()
	if len(publications) != 1 {
		t.Fatal("restart duplicated publication")
	}
}

func TestInvalidModelResponseDoesNotBecomeDrop(t *testing.T) {
	r, _, input, _ := fixture(t, &classifier{invalid: true})
	writeConversation(t, input)
	if err := r.Collect(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := r.Normalize(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := r.Screen(context.Background(), false); err == nil {
		t.Fatal("missing targets accepted")
	}
	status, err := r.Status()
	if err != nil {
		t.Fatal(err)
	}
	if status["dropped"] != 0 || status["failed"] == 0 {
		t.Fatalf("failure became completed decision: %v", status)
	}
}

func TestRawExclusionAndOriginalBytes(t *testing.T) {
	r, c, input, root := fixture(t, nil)
	r.Close()
	c.Sources[0].Kind = "markdown"
	c.Sources[0].ID = "notes"
	c.Policy.ExcludeText = []string{"DO-NOT-STORE"}
	r, err := Open(root, c, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for name, text := range map[string]string{"allowed.md": "# Plan\n\nOriginal  spacing.\n", "denied.md": "DO-NOT-STORE secret"} {
		if err := os.WriteFile(filepath.Join(input, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Collect(context.Background()); err != nil {
		t.Fatal(err)
	}
	raw, err := r.Raw(100)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 1 || string(raw[0].Data) != "# Plan\n\nOriginal  spacing.\n" {
		t.Fatalf("raw bytes changed: %v", raw)
	}
	all, err := os.ReadFile(filepath.Join(root, "senses", "v2.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(all), "DO-NOT-STORE") {
		t.Fatal("denied content persisted")
	}
}

func TestDeniedRelativeToolAlsoDeniesResult(t *testing.T) {
	r, c, input, root := fixture(t, nil)
	r.Close()
	c.Policy.ExcludePaths = []string{filepath.Join(input, "private")}
	r, err := Open(root, c, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	records := []any{
		map[string]any{"type": "session_meta", "payload": map[string]any{"cwd": input}},
		map[string]any{"type": "response_item", "payload": map[string]any{"type": "function_call", "name": "Read", "call_id": "call-1", "arguments": "{\"path\":\"private/key\"}"}},
		map[string]any{"type": "response_item", "payload": map[string]any{"type": "function_call_output", "call_id": "call-1", "output": "DO-NOT-LEAK-OUTPUT"}},
	}
	var text strings.Builder
	for _, record := range records {
		data, _ := json.Marshal(record)
		text.Write(data)
		text.WriteByte('\n')
	}
	os.WriteFile(filepath.Join(input, "tools.jsonl"), []byte(text.String()), 0600)
	if err := r.Collect(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, raw := range mustRaw(t, r) {
		if strings.Contains(string(raw.Data), "DO-NOT-LEAK") {
			t.Fatal("result bypassed denied call policy")
		}
	}
}

func mustRaw(t *testing.T, r *Runtime) []model.Raw {
	t.Helper()
	raw, err := r.Raw(1000)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestRealCortexFragmentAndImmutableReplay(t *testing.T) {
	cortex := os.Getenv("SENSES_TEST_CORTEX")
	if cortex == "" {
		t.Skip("set SENSES_TEST_CORTEX for the real CLI")
	}
	r, c, input, root := fixture(t, nil)
	r.Close()
	c.Sources[0].Kind = "markdown"
	c.Sources[0].ID = "notes"
	c.Screening.Default = "keep"
	c.Delivery.Cortex = cortex
	r, err := Open(root, c, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	os.WriteFile(filepath.Join(input, "plan.md"), []byte("# Exhibition\n\nUse white paper for the winter exhibition only."), 0600)
	if err := r.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	publications, err := r.Publications()
	if err != nil || len(publications) != 1 || publications[0].State != "delivered" || !strings.HasPrefix(publications[0].Key, "md:") {
		t.Fatalf("fragment ingestion failed: %#v %v", publications, err)
	}
	query := func(command string, request string) map[string]any {
		t.Helper()
		process := exec.Command(cortex, command)
		process.Env = append(os.Environ(), "AKASHA_DATA="+root)
		process.Stdin = strings.NewReader(request)
		data, err := process.Output()
		if err != nil {
			t.Fatal(err)
		}
		var response map[string]any
		if json.Unmarshal(data, &response) != nil {
			t.Fatal("invalid Cortex JSON")
		}
		return response
	}
	before := query("inspect", `{"aggregate":"count","type":"memory"}`)
	if before["count"] != float64(1) {
		t.Fatalf("one source block produced wrapper-only memories: %v", before)
	}
	if err := r.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	after := query("inspect", `{"aggregate":"count","type":"memory"}`)
	if before["count"] != after["count"] {
		t.Fatal("rerun duplicated memories")
	}
	recall := query("recall", `{"cue":"winter exhibition","limit":5}`)
	if len(recall["items"].([]any)) == 0 {
		t.Fatal("selected original text not recalled")
	}
	evidence, err := r.Resolve(publications[0].Key)
	if err != nil || len(evidence["blocks"].([]model.Block)) == 0 {
		t.Fatalf("source resolution failed: %v", err)
	}
}
