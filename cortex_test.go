package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func realCortex(t *testing.T) string {
	t.Helper()
	path := os.Getenv("SENSES_TEST_CORTEX")
	if path == "" {
		t.Skip("set SENSES_TEST_CORTEX to enable real Cortex integration")
	}
	path, err := exec.LookPath(path)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCortexRoundTripAndLostReceipt(t *testing.T) {
	cortex := realCortex(t)
	a, p := fixture(t)
	os.WriteFile(filepath.Join(p, "note.md"), []byte("Commitment: FROST-EXPERIMENT launches Thursday"), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	if err := a.Screen(); err != nil {
		t.Fatal(err)
	}
	// First invocation commits to real Cortex, then loses the receipt.
	wrapper := filepath.Join(t.TempDir(), "lose-receipt.py")
	marker := wrapper + ".committed"
	program := fmt.Sprintf("#!/usr/bin/python3\nimport os, subprocess, sys\np = subprocess.run([%q, 'mutate'], input=sys.stdin.buffer.read(), capture_output=True)\nif p.returncode: sys.exit(p.returncode)\nif not os.path.exists(%q):\n open(%q, 'w').close()\n sys.exit(1)\nsys.stdout.buffer.write(p.stdout)\n", cortex, marker, marker)
	if err := os.WriteFile(wrapper, []byte(program), 0700); err != nil {
		t.Fatal(err)
	}
	a.Config.Cortex = wrapper
	if err := a.Deliver(); err == nil {
		t.Fatal("lost receipt must be uncertain")
	}
	batch := string(a.State.Selections[0].Batch)
	if batch == "" || a.State.Selections[0].Receipt != nil {
		t.Fatal("missing prepared addition")
	}
	config, root := a.Config, a.Root
	a.Close()
	b, err := Open(root, config)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err = b.Deliver(); err != nil {
		t.Fatal(err)
	}
	if string(b.State.Selections[0].Batch) != batch {
		t.Fatal("retry changed batch")
	}
	if !strings.Contains(string(b.State.Selections[0].Receipt), `"applied":false`) {
		t.Fatalf("want deduplicated receipt, got %s", b.State.Selections[0].Receipt)
	}
	if err = b.Deliver(); err != nil {
		t.Fatal(err)
	}
	query := func(command, input string) map[string]any {
		t.Helper()
		cmd := exec.Command(cortex, command)
		cmd.Env = append(os.Environ(), "AKASHA_DATA="+root)
		cmd.Stdin = strings.NewReader(input)
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		var v map[string]any
		if err = json.Unmarshal(out, &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	count := query("inspect", `{"aggregate":"count","type":"memory"}`)
	if count["count"] != float64(1) {
		t.Fatalf("duplicate or missing memory: %v", count)
	}
	recall := query("recall", `{"cue":"FROST-EXPERIMENT"}`)
	items, ok := recall["items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("recall failed: %v", recall)
	}
	source := items[0].(map[string]any)["source"].(string)
	evidence := b.Read(source)
	if len(evidence) != 1 || !strings.Contains(evidence[0].Text, "FROST-EXPERIMENT") {
		t.Fatal("Cortex source did not resolve to immutable evidence")
	}
	t.Logf("real Cortex: one memory, replay applied:false, recall and source resolution passed")
}

func TestAllAdaptersReachRealCortex(t *testing.T) {
	cortex := realCortex(t)
	a, p := fixture(t)
	a.Config.Cortex = cortex
	a.Config.Sources = nil
	for _, kind := range []string{"markdown", "claude", "codex"} {
		dir := filepath.Join(p, kind)
		os.Mkdir(dir, 0700)
		a.Config.Sources = append(a.Config.Sources, Source{ID: kind, Kind: kind, Root: dir, Screen: true, Deliver: true})
		if kind == "markdown" {
			os.WriteFile(filepath.Join(dir, "note.md"), []byte("Commitment: MINT-EXPERIMENT launches Thursday"), 0600)
		} else {
			data, err := os.ReadFile("testdata/" + kind + ".jsonl")
			if err != nil {
				t.Fatal(err)
			}
			os.WriteFile(filepath.Join(dir, "session.jsonl"), []byte(strings.ReplaceAll(string(data), "/synthetic/project", dir)), 0600)
		}
	}
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	if len(a.State.Observations) != 7 {
		t.Fatalf("want seven observations, got %d", len(a.State.Observations))
	}
	if err := a.Screen(); err != nil {
		t.Fatal(err)
	}
	if len(a.State.Assessments) != 7 || len(a.State.Selections) != 3 {
		t.Fatal("screening lost observations or skips")
	}
	if err := a.Deliver(); err != nil {
		t.Fatal(err)
	}
	for _, s := range a.State.Selections {
		if s.Receipt == nil {
			t.Fatal("missing receipt")
		}
	}
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	if err := a.Screen(); err != nil {
		t.Fatal(err)
	}
	if err := a.Deliver(); err != nil {
		t.Fatal(err)
	}
	if len(a.State.Selections) != 3 {
		t.Fatal("rerun duplicated selections")
	}
	t.Log("three adapters -> seven observations -> three Cortex receipts; rerun unchanged")
}
