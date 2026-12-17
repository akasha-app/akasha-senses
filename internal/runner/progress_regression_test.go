package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/akasha-app/akasha-senses/internal/config"
	"github.com/akasha-app/akasha-senses/internal/identity"
	"github.com/akasha-app/akasha-senses/internal/llm"
	"github.com/akasha-app/akasha-senses/internal/model"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func progressMarkdown(t *testing.T, twoSources bool) (*Runtime, string, string) {
	t.Helper()
	root := t.TempDir()
	a := filepath.Join(root, "a")
	b := filepath.Join(root, "b")
	os.Mkdir(a, 0700)
	os.Mkdir(b, 0700)
	c := config.Default()
	c.Storage.QuotaBytes = 64 << 20
	c.Delivery.InstanceID = "review"
	c.Screening.Default = "keep"
	c.Sources = []config.Source{{ID: "a", Kind: "markdown", Root: a, Collect: true, Normalize: true, Screen: true, Deliver: true}}
	if twoSources {
		c.Sources = append(c.Sources, config.Source{ID: "b", Kind: "markdown", Root: b, Collect: true, Normalize: true, Screen: true, Deliver: true})
	}
	r, err := Open(filepath.Join(root, "data"), c, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	return r, a, b
}
func progressStages(t *testing.T, stages ...func(context.Context) error) {
	t.Helper()
	for _, stage := range stages {
		if err := stage(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestProgressPausedNormalizationDoesNotStarveOtherSource(t *testing.T) {
	r, a, b := progressMarkdown(t, true)
	r.Config.Sources[0].Normalize = false
	r.Config.Runner.NormalizeRecords = 1
	os.WriteFile(filepath.Join(a, "one.md"), []byte("Collect only."), 0600)
	os.WriteFile(filepath.Join(b, "two.md"), []byte("Normalize this."), 0600)
	progressStages(t, r.Collect, r.Normalize, r.Normalize, r.Normalize)
	rows, _ := r.Store.Query("SELECT source,normalized FROM raw ORDER BY seq")
	t.Logf("after three passes: source/normalized=%v", rows)
	if len(rows) != 2 || rows[1][1] != "1" {
		t.Fatal("active source never normalized behind collect-only source")
	}
	r.Config.Sources[0].Normalize = true
	progressStages(t, r.Normalize)
	rows, _ = r.Store.Query("SELECT normalized FROM raw WHERE source='a'")
	if rows[0][0] != "1" {
		t.Fatal("re-enabled source did not resume")
	}
}
func TestProgressPausedExportDoesNotStarveOtherSource(t *testing.T) {
	r, a, b := progressMarkdown(t, true)
	r.Config.Runner.Publications = 1
	os.WriteFile(filepath.Join(a, "one.md"), []byte("First permitted fact."), 0600)
	os.WriteFile(filepath.Join(b, "two.md"), []byte("Second permitted fact."), 0600)
	progressStages(t, r.Collect, r.Normalize, func(ctx context.Context) error { return r.Screen(ctx, false) })
	rows, _ := r.Store.Query("SELECT source FROM documents ORDER BY id LIMIT 1")
	for i := range r.Config.Sources {
		if r.Config.Sources[i].ID == rows[0][0] {
			r.Config.Sources[i].Deliver = false
		}
	}
	progressStages(t, r.Export, r.Export, r.Export)
	pubs, _ := r.Publications()
	t.Logf("paused source=%s publications after three passes=%d", rows[0][0], len(pubs))
	if len(pubs) != 1 {
		t.Fatal("active source never exported behind paused source")
	}
	for i := range r.Config.Sources {
		r.Config.Sources[i].Deliver = true
	}
	progressStages(t, r.Export)
	pubs, _ = r.Publications()
	if len(pubs) != 2 {
		t.Fatal("re-enabled export did not resume")
	}
}
func TestProgressClaudeThinkingAndToolDoesNotStopLaterMessages(t *testing.T) {
	root := t.TempDir()
	input := filepath.Join(root, "input")
	os.Mkdir(input, 0700)
	c := config.Default()
	c.Storage.QuotaBytes = 64 << 20
	c.Sources = []config.Source{{ID: "claude", Kind: "claude", Root: input, Collect: true, Normalize: true}}
	r, err := Open(filepath.Join(root, "data"), c, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	records := []any{
		map[string]any{"type": "user", "cwd": input, "message": map[string]any{"role": "user", "content": "Initial visible task."}},
		map[string]any{"type": "assistant", "cwd": input, "message": map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "thinking", "thinking": "private generated thought"}, map[string]any{"type": "tool_use", "id": "call1", "name": "Bash", "input": map[string]any{"command": "true"}}}}},
		map[string]any{"type": "user", "cwd": input, "message": map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "tool_use_id": "call1", "content": "finished"}, map[string]any{"type": "tool_result", "tool_use_id": "unknown-call", "content": "unresolved generated result"}}}},
		map[string]any{"type": "user", "cwd": input, "message": map[string]any{"role": "user", "content": "Next visible task."}},
	}
	fd, _ := os.Create(filepath.Join(input, "session.jsonl"))
	for _, record := range records {
		json.NewEncoder(fd).Encode(record)
	}
	fd.Close()
	progressStages(t, r.Collect, r.Collect, r.Collect)
	raws, _ := r.Raw(1000)
	found := false
	for _, raw := range raws {
		if strings.Contains(string(raw.Data), "Next visible") {
			found = true
		}
		if strings.Contains(string(raw.Data), "private generated thought") || strings.Contains(string(raw.Data), "finished") {
			t.Fatal("omitted compound or its result was retained")
		}
	}
	cp, _ := r.Store.Query("SELECT checkpoint FROM objects")
	gaps, _ := r.Store.Query("SELECT reason FROM coverage ORDER BY reason")
	t.Logf("raw count=%d checkpoint=%v gaps=%v", len(raws), cp, gaps)
	if !found {
		t.Fatal("known omitted thinking/tool call leaves acquisition stuck at its result")
	}
}
func TestProgressLargeRawDoesNotBlockReadCursor(t *testing.T) {
	r, a, _ := progressMarkdown(t, false)
	os.WriteFile(filepath.Join(a, "a-large.md"), []byte(strings.Repeat("a", 3<<20)), 0600)
	os.WriteFile(filepath.Join(a, "z-small.md"), []byte("Later small fact."), 0600)
	progressStages(t, r.Collect)
	page, err := r.ReadPage("raw", "", 1)
	t.Logf("read error=%v next cursor empty=%v", err, page.Next == "")
	if err != nil {
		t.Fatal("permitted raw prevents paging to later evidence")
	}
	if len(page.Items) != 1 || page.Next == "" || page.Complete {
		t.Fatal("reference page did not preserve its window", page)
	}
	var reference struct {
		Kind, ID, Reference, SHA256 string
		Bytes                       int
	}
	if err := json.Unmarshal(page.Items[0], &reference); err != nil {
		t.Fatal(err)
	}
	if reference.Kind != "raw-reference" || reference.Reference == "" || reference.Bytes <= 4<<20 {
		t.Fatal("missing explicit body reference", reference)
	}
	var body []byte
	for next, steps := reference.Reference, 0; next != ""; steps++ {
		if steps > 100 {
			t.Fatal("body continuation did not terminate")
		}
		chunk, err := r.Resolve(next)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(chunk)
		if err != nil {
			t.Fatal(err)
		}
		if len(encoded) > 4<<20 {
			t.Fatal("body chunk exceeded the response budget")
		}
		var response struct {
			Kind, ID, Encoding, Next, SHA256 string
			Offset, Bytes                    int
			Data                             []byte
		}
		if err := json.Unmarshal(encoded, &response); err != nil {
			t.Fatal(err)
		}
		if response.Kind != "raw-body" || response.Encoding != "json" || response.ID != reference.ID || response.Offset != len(body) || response.Bytes != reference.Bytes || response.SHA256 != reference.SHA256 {
			t.Fatal("inconsistent raw continuation")
		}
		body = append(body, response.Data...)
		next = response.Next
	}
	var raw model.Raw
	if json.Unmarshal(body, &raw) != nil || string(raw.Data) != strings.Repeat("a", 3<<20) || raw.ID != reference.ID || identity.Hash(body) != reference.SHA256 {
		t.Fatal("original raw JSON was not preserved")
	}
	second, err := r.ReadPage("raw", page.Next, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Items) != 1 || !second.Complete {
		t.Fatal("later record remained blocked")
	}
	if json.Unmarshal(second.Items[0], &raw) != nil || string(raw.Data) != "Later small fact." {
		t.Fatal("wrong later raw record")
	}
	prefix := strings.TrimSuffix(reference.Reference, "/0")
	for _, invalid := range []string{prefix + "/-1", prefix + "/999999999999", "senses://raw/" + reference.ID + "/" + strings.Repeat("0", 64) + "/0"} {
		if _, err := r.Resolve(invalid); err == nil {
			t.Fatal("invalid reference accepted")
		}
	}
	r.Config.Policy.ExcludeText = []string{"aaaa"}
	if _, err := r.Resolve(reference.Reference); err == nil {
		t.Fatal("raw continuation bypassed revoked policy")
	}
}

type progressContextProvider struct{ reverse, dropAll bool }

func (p *progressContextProvider) Infer(_ context.Context, request model.Request) (llm.Response, error) {
	response := model.Response{Version: 2}
	for _, d := range request.Documents {
		exhibition := false
		for _, b := range d.Blocks {
			if strings.Contains(b.Text, "exhibition") {
				exhibition = true
			}
		}
		result := model.DocumentResult{ID: d.ID}
		for _, target := range d.Targets {
			decision := model.Decision{Target: target, Decision: "drop", Support: []string{}, Reason: "routine"}
			for _, b := range d.Blocks {
				if !p.dropAll && b.ID == target && strings.Contains(b.Text, "Use white") {
					decision.Decision = "defer"
					decision.Reason = "insufficient_context"
					if exhibition {
						decision.Decision = "keep"
						decision.Reason = "material_change"
					}
				}
			}
			result.Decisions = append(result.Decisions, decision)
		}
		response.Documents = append(response.Documents, result)
	}
	if p.reverse {
		for i, j := 0, len(response.Documents)-1; i < j; i, j = i+1, j-1 {
			response.Documents[i], response.Documents[j] = response.Documents[j], response.Documents[i]
		}
	}
	data, _ := json.Marshal(response)
	return llm.Response{Data: data}, nil
}
func TestProgressRescreenDoesNotRegressResolvedTargetByResponseOrder(t *testing.T) {
	p := &progressContextProvider{}
	r, _, input, _ := fixture(t, p)
	path := filepath.Join(input, "late.jsonl")
	appendRecords := func(records ...any) {
		fd, _ := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		defer fd.Close()
		for _, record := range records {
			json.NewEncoder(fd).Encode(record)
		}
	}
	message := func(text string) any {
		return map[string]any{"type": "response_item", "payload": map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": text}}}}
	}
	appendRecords(map[string]any{"type": "session_meta", "payload": map[string]any{"cwd": input}}, message("Use white for this one."))
	progressStages(t, r.Collect, r.Normalize, func(ctx context.Context) error { return r.Screen(ctx, false) })
	appendRecords(message("This refers to the winter exhibition."))
	progressStages(t, r.Collect, r.Normalize, func(ctx context.Context) error { return r.Screen(ctx, false) })
	before, _ := r.Store.Query("SELECT target,decision FROM decisions WHERE decision='keep'")
	if len(before) != 1 {
		t.Fatal("setup did not resolve target", before)
	}
	p.reverse = true
	progressStages(t, func(ctx context.Context) error { return r.Screen(ctx, true) })
	after, _ := r.Store.Query("SELECT decision FROM decisions WHERE target=?", before[0][0])
	t.Logf("before=keep after=%s (same per-view judgments, reversed document response order)", after[0][0])
	if after[0][0] != "keep" {
		t.Fatal("old context overwrote the resolution from newer context")
	}
	p.dropAll = true
	r.Config.Screening.Criterion = "Drop the generated fixture under the new criterion."
	progressStages(t, func(ctx context.Context) error { return r.Screen(ctx, true) })
	after, _ = r.Store.Query("SELECT decision FROM decisions WHERE target=?", before[0][0])
	if after[0][0] != "drop" {
		t.Fatal("latest view could not be reassessed")
	}
	r.Config.Screening.Default = "keep"
	progressStages(t, func(ctx context.Context) error { return r.Screen(ctx, true) })
	for i := 0; i < 2; i++ {
		progressStages(t, func(ctx context.Context) error { return r.Screen(ctx, false) })
	}
	status, err := r.Status()
	if err != nil || status["pending"] != 0 {
		t.Fatal("superseded rule views remained pending", err, status)
	}
}
func TestProgressExhaustedDeliveryDoesNotStarveOtherPublication(t *testing.T) {
	actual := os.Getenv("SENSES_TEST_CORTEX")
	if actual == "" {
		t.Skip("requires Cortex")
	}
	r, a, _ := progressMarkdown(t, false)
	r.Config.Runner.Publications = 2
	r.Config.Screening.Attempts = 1
	marker := filepath.Join(t.TempDir(), "blocked-path")
	wrapper := filepath.Join(t.TempDir(), "cortex")
	script := "#!/usr/bin/python3\nimport os,sys\nfrom pathlib import Path\nmarker=Path(" + strconv.Quote(marker) + ")\nif sys.argv[1]=='fragment' and marker.exists() and sys.argv[2]==marker.read_text(): sys.exit(1)\nactual=" + strconv.Quote(actual) + "\nos.execv(actual,[actual,*sys.argv[1:]])\n"
	os.WriteFile(wrapper, []byte(script), 0700)
	r.Config.Delivery.Cortex = wrapper
	os.WriteFile(filepath.Join(a, "a.md"), []byte("Exhibition choice A."), 0600)
	os.WriteFile(filepath.Join(a, "b.md"), []byte("Exhibition choice B."), 0600)
	progressStages(t, r.Collect, r.Normalize, func(ctx context.Context) error { return r.Screen(ctx, false) }, r.Export)
	pubs, _ := r.Publications()
	if len(pubs) != 2 {
		t.Fatal("need two publications", len(pubs))
	}
	os.WriteFile(marker, []byte(pubs[0].Path), 0600)
	r.Config.Runner.Publications = 1
	for i := 0; i < 4; i++ {
		err := r.Ingest(context.Background())
		t.Logf("ingest pass %d: %v", i+1, err)
		if i == 0 {
			if err == nil {
				t.Fatal("fixture did not produce the failed delivery")
			}
			// Reopen a pre-index v2 outbox to exercise the additive metadata upgrade.
			for _, sql := range []string{"DROP TRIGGER IF EXISTS publications_attempts_insert", "DROP TRIGGER IF EXISTS publications_attempts_update", "DROP TABLE IF EXISTS delivery_attempts"} {
				if _, err := r.Store.Exec(sql); err != nil {
					t.Fatal(err)
				}
			}
			root, c := r.Root(), r.Config
			r.Close()
			r, err = Open(root, c, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(r.Close)
		}
	}
	after, _ := r.Publications()
	for _, pub := range after {
		t.Logf("publication %s state=%s attempts=%d failure=%s", pub.ID[:8], pub.State, pub.Attempts, pub.Failure)
	}
	if after[1].State != "delivered" {
		t.Fatal(fmt.Sprintf("healthy publication never attempted: state=%s attempts=%d", after[1].State, after[1].Attempts))
	}
	status, err := r.Status()
	if err != nil {
		t.Fatal(err)
	}
	if status["delivery_exhausted"] != 1 || after[0].Attempts != 1 || after[0].State == "delivered" {
		t.Fatal("exhaustion was not retained visibly", status)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	if err := r.Retry(after[0].ID); err != nil {
		t.Fatal(err)
	}
	progressStages(t, r.Ingest)
	resumed, _ := r.Publications()
	if resumed[0].State != "delivered" || resumed[0].ID != pubs[0].ID || resumed[0].Path != pubs[0].Path || resumed[0].Digest != pubs[0].Digest {
		t.Fatal("explicit retry changed publication identity")
	}
}

func TestProgressPolicyHeldDeliveryDoesNotStarveOtherPublication(t *testing.T) {
	actual := os.Getenv("SENSES_TEST_CORTEX")
	if actual == "" {
		t.Skip("requires Cortex")
	}
	r, a, _ := progressMarkdown(t, false)
	r.Config.Delivery.Cortex = actual
	r.Config.Runner.Publications = 2
	if err := os.WriteFile(filepath.Join(a, "a.md"), []byte("Exhibition choice A."), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a, "b.md"), []byte("Exhibition choice B."), 0600); err != nil {
		t.Fatal(err)
	}
	progressStages(t, r.Collect, r.Normalize, func(ctx context.Context) error { return r.Screen(ctx, false) }, r.Export)
	pubs, err := r.Publications()
	if err != nil || len(pubs) != 2 {
		t.Fatal("need two publications", err)
	}
	rows, err := r.Store.Query("SELECT body FROM blocks WHERE id=?", pubs[0].Targets[0])
	if err != nil {
		t.Fatal(err)
	}
	var blocked model.Block
	if err := json.Unmarshal([]byte(rows[0][0]), &blocked); err != nil {
		t.Fatal(err)
	}
	r.Config.Policy.ExcludeText = []string{blocked.Text}
	r.Config.Runner.Publications = 1
	if err := r.Ingest(context.Background()); err == nil {
		t.Fatal("revoked input was not held")
	}
	progressStages(t, r.Ingest)
	after, err := r.Publications()
	if err != nil {
		t.Fatal(err)
	}
	if after[0].Attempts != 0 || after[1].State != "delivered" {
		t.Fatal("policy hold blocked unrelated delivery")
	}
	r.Config.Policy.ExcludeText = nil
	progressStages(t, r.Ingest)
	after, err = r.Publications()
	if err != nil {
		t.Fatal(err)
	}
	if after[0].State != "delivered" || after[0].ID != pubs[0].ID {
		t.Fatal("policy regrant did not resume the original publication")
	}
}
