package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/akasha-app/akasha-senses/internal/llm"
	"github.com/akasha-app/akasha-senses/internal/model"
)

func TestBatchesAndRunBudgetResume(t *testing.T) {
	provider := &classifier{}
	r, c, input, root := fixture(t, provider)
	r.Close()
	c.Sources[0].ID = "notes"
	c.Sources[0].Kind = "markdown"
	c.Screening.MaxCalls = 2
	r, err := Open(root, c, provider)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for i := 0; i < 24; i++ {
		if err := os.WriteFile(filepath.Join(input, fmt.Sprintf("note-%02d.md", i)), []byte(fmt.Sprintf("Use white for exhibition %d.", i)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Collect(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := r.Normalize(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := r.Screen(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if len(provider.requests) > 2 {
		t.Fatal("per-pass call budget exceeded")
	}
	if err := r.Screen(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	status, _ := r.Status()
	if status["kept"] != 24 || len(provider.requests) >= 24 {
		t.Fatalf("not batched or incomplete: %v calls=%d", status, len(provider.requests))
	}
	batched := false
	for _, request := range provider.requests {
		if len(request.Documents) > 1 {
			batched = true
		}
	}
	if !batched {
		t.Fatal("each document became an independent invocation")
	}
}

type deferUntilContext struct{ classifier }

func (p *deferUntilContext) Infer(ctx context.Context, request model.Request) (llm.Response, error) {
	hasContext := false
	for _, d := range request.Documents {
		for _, b := range d.Blocks {
			if strings.Contains(b.Text, "exhibition") {
				hasContext = true
			}
		}
	}
	if hasContext {
		return p.classifier.Infer(ctx, request)
	}
	response := model.Response{Version: 2}
	for _, d := range request.Documents {
		result := model.DocumentResult{ID: d.ID}
		for _, target := range d.Targets {
			result.Decisions = append(result.Decisions, model.Decision{Target: target, Decision: "defer", Support: []string{}, Reason: "insufficient_context"})
		}
		response.Documents = append(response.Documents, result)
	}
	data, _ := json.Marshal(response)
	return llm.Response{Data: data}, nil
}

func TestLateContextRequeuesDeferredObservation(t *testing.T) {
	provider := &deferUntilContext{}
	r, _, input, _ := fixture(t, provider)
	meta := map[string]any{"type": "session_meta", "payload": map[string]any{"cwd": input}}
	message := func(text string) map[string]any {
		return map[string]any{"type": "response_item", "payload": map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": text}}}}
	}
	path := filepath.Join(input, "late.jsonl")
	fd, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range []any{meta, message("Use white for this one.")} {
		json.NewEncoder(fd).Encode(record)
	}
	fd.Close()
	for _, stage := range []func(context.Context) error{r.Collect, r.Normalize, func(ctx context.Context) error { return r.Screen(ctx, false) }} {
		if err := stage(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	status, _ := r.Status()
	if status["deferred"] != 1 {
		t.Fatalf("missing initial defer: %v", status)
	}
	fd, _ = os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	json.NewEncoder(fd).Encode(message("By this one I meant the winter exhibition."))
	fd.Close()
	for _, stage := range []func(context.Context) error{r.Collect, r.Normalize, func(ctx context.Context) error { return r.Screen(ctx, false) }} {
		if err := stage(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	status, _ = r.Status()
	if status["kept"] != 1 {
		t.Fatalf("late context never reassessed the earlier target: %v", status)
	}
}

func TestPolicyChangeBlocksUnsentEvidence(t *testing.T) {
	r, _, input, _ := fixture(t, &classifier{})
	writeConversation(t, input)
	for _, stage := range []func(context.Context) error{r.Collect, r.Normalize, func(ctx context.Context) error { return r.Screen(ctx, false) }, r.Export} {
		if err := stage(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	publications, _ := r.Publications()
	if len(publications) != 1 {
		t.Fatal("no publication")
	}
	r.Config.Policy.ExcludeText = []string{"exhibition"}
	if err := r.Ingest(context.Background()); err == nil {
		t.Fatal("revoked context did not block delivery")
	}
	if _, err := r.Resolve(publications[0].ID); err == nil {
		t.Fatal("revoked dependency remained readable through publication")
	}
}

func TestLocalRulesDoNotRequireRemoteDataGrant(t *testing.T) {
	provider := &classifier{}
	r, c, input, root := fixture(t, provider)
	r.Close()
	c.LLM.Provider = "codex"
	c.LLM.Mode = "remote"
	c.Screening.Default = "keep"
	r, err := Open(root, c, provider)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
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
	status, _ := r.Status()
	if len(provider.requests) != 0 || status["kept"] != 3 {
		t.Fatalf("local rules were routed through remote grant checks: %v", status)
	}
}
