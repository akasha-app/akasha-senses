package runner

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/akasha-app/akasha-senses/internal/config"
	"github.com/akasha-app/akasha-senses/internal/model"
)

func dependencyClaude(t *testing.T, records []map[string]any) *Runtime {
	t.Helper()
	root := t.TempDir()
	input := filepath.Join(root, "input")
	if err := os.Mkdir(input, 0700); err != nil {
		t.Fatal(err)
	}
	c := config.Default()
	c.Storage.QuotaBytes = 64 << 20
	c.Screening.Default = "keep"
	c.Sources = []config.Source{{ID: "claude", Kind: "claude", Root: input, Collect: true, Normalize: true, Screen: true}}
	r, err := Open(filepath.Join(root, "data"), c, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	fd, err := os.Create(filepath.Join(input, "session.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range records {
		record["cwd"] = input
		if err := json.NewEncoder(fd).Encode(record); err != nil {
			fd.Close()
			t.Fatal(err)
		}
	}
	if err := fd.Close(); err != nil {
		t.Fatal(err)
	}
	progressStages(t, r.Collect)
	return r
}

func dependencyMessage(id, parent, text string) map[string]any {
	return map[string]any{"type": "user", "uuid": id, "parentUuid": parent, "message": map[string]any{"role": "user", "content": text}}
}

func TestReviewEveryToolResultGuardSurvivesPolicyChange(t *testing.T) {
	r := dependencyClaude(t, []map[string]any{
		{"type": "assistant", "message": map[string]any{"role": "assistant", "content": []any{
			map[string]any{"type": "tool_use", "id": "one", "name": "Bash", "input": map[string]any{"command": "<restricted-first>"}},
			map[string]any{"type": "tool_use", "id": "two", "name": "Bash", "input": map[string]any{"command": "<restricted-second>"}},
		}}},
		{"type": "user", "message": map[string]any{"role": "user", "content": []any{
			map[string]any{"type": "tool_result", "tool_use_id": "one", "content": "first-output"},
			map[string]any{"type": "tool_result", "tool_use_id": "two", "content": "second-output"},
		}}},
	})
	raws, err := r.Raw(100)
	if err != nil || len(raws) != 2 {
		t.Fatal("missing fixture records", err, len(raws))
	}
	for _, raw := range raws {
		if !strings.Contains(string(raw.Data), "first-output") {
			continue
		}
		if len(raw.Guards) != 2 {
			t.Fatal("missing contributing call guards")
		}
		legacy := raw
		legacy.Guard = legacy.Guards[1]
		legacy.Guards = nil
		body, err := json.Marshal(legacy)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.Store.Exec("UPDATE raw SET body=? WHERE id=?", string(body), raw.ID); err != nil {
			t.Fatal(err)
		}
		legacyPage, err := r.ReadPage("raw", "", 100)
		if err != nil || len(legacyPage.Items) != 1 {
			t.Fatal("incomplete legacy guards were not withheld", err, len(legacyPage.Items))
		}
		body, err = json.Marshal(raw)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.Store.Exec("UPDATE raw SET body=? WHERE id=?", string(body), raw.ID); err != nil {
			t.Fatal(err)
		}
	}
	for _, excluded := range []string{"<restricted-first>", "<restricted-second>"} {
		r.Config.Policy.ExcludeText = []string{excluded}
		page, err := r.ReadPage("raw", "", 100)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range page.Items {
			var raw model.Raw
			if err := json.Unmarshal(item, &raw); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw.Data), "first-output") {
				t.Fatalf("combined result remained readable after revoking %s", excluded)
			}
		}
	}
}

func TestReviewReplyDependencySurvivesNormalizationPassBoundary(t *testing.T) {
	r := dependencyClaude(t, []map[string]any{dependencyMessage("parent", "", "Which exhibition?"), dependencyMessage("child", "parent", "The winter one.")})
	r.Config.Runner.NormalizeRecords = 1
	progressStages(t, r.Normalize, r.Normalize)
	rows, err := r.Store.Query("SELECT body FROM blocks ORDER BY seq")
	if err != nil || len(rows) != 2 {
		t.Fatal(err, rows)
	}
	var parent, child model.Block
	if json.Unmarshal([]byte(rows[0][0]), &parent) != nil || json.Unmarshal([]byte(rows[1][0]), &child) != nil {
		t.Fatal("invalid blocks")
	}
	if len(child.Required) != 1 || child.Required[0] != parent.ID {
		t.Fatalf("reply lost common-ID parent dependency: %v", child.Required)
	}
	provider := &classifier{}
	r.Provider = provider
	r.Config.Screening.Default = "model"
	progressStages(t, func(ctx context.Context) error { return r.Screen(ctx, false) })
	request, err := json.Marshal(provider.requests)
	if err != nil || !strings.Contains(string(request), `"native_id":"parent"`) || !strings.Contains(string(request), `"parent_id":"parent"`) {
		t.Fatal("screening input lost native reply identities", err, string(request))
	}
}

func TestReviewToolDependencyDoesNotCrossExclusionBoundary(t *testing.T) {
	r := dependencyClaude(t, []map[string]any{
		{"type": "assistant", "message": map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "tool_use", "id": "one", "name": "Bash", "input": map[string]any{"command": "true"}}}}},
		dependencyMessage("excluded", "", "omit-this-message"),
		{"type": "user", "message": map[string]any{"role": "user", "content": []any{
			map[string]any{"type": "tool_result", "tool_use_id": "one", "content": "completed"},
		}}},
	})
	// Reacquire under an exclusion so collection records the policy barrier.
	// The fixture has not normalized anything yet; a fresh store retains the same input.
	c := r.Config
	c.Policy.ExcludeText = []string{"omit-this-message"}
	c.Runner.NormalizeRecords = 1
	fresh, err := Open(filepath.Join(t.TempDir(), "data"), c, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(fresh.Close)
	progressStages(t, fresh.Collect, fresh.Normalize, fresh.Normalize)
	rows, err := fresh.Store.Query("SELECT body FROM blocks WHERE json_extract(body,'$.kind')='tool_result'")
	if err != nil || len(rows) != 1 {
		t.Fatal(err, rows)
	}
	var result model.Block
	if err := json.Unmarshal([]byte(rows[0][0]), &result); err != nil {
		t.Fatal(err)
	}
	if !result.Missing || len(result.Required) != 0 {
		t.Fatalf("tool call crossed policy boundary: missing=%v required=%v", result.Missing, result.Required)
	}
	progressStages(t, func(ctx context.Context) error { return fresh.Screen(ctx, false) })
	decisions, err := fresh.Store.Query("SELECT decision FROM decisions WHERE target=?", result.ID)
	if err != nil || len(decisions) != 1 || decisions[0][0] != "defer" {
		t.Fatal("missing antecedent was not deferred", err, decisions)
	}
}
