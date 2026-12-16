package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContextAndImmutableUnits(t *testing.T) {
	a, p := fixture(t)
	a.Config.Sources[0].Kind = "claude"
	data := `{"type":"user","cwd":"` + p + `","message":{"role":"user","content":"The Orchid pickup was Friday."}}
{"type":"user","cwd":"` + p + `","message":{"role":"user","content":"Actually, Thursday is possible but unconfirmed."}}
`
	os.WriteFile(filepath.Join(p, "session.jsonl"), []byte(data), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	if err := a.ensureUnits(); err != nil {
		t.Fatal(err)
	}
	if len(a.State.Units) != 2 || len(a.State.Units[1].Context) != 1 {
		t.Fatal("missing prior conversation context")
	}
	if !strings.Contains(a.State.Units[1].Context[0].Text, "Orchid") {
		t.Fatal("wrong context")
	}
	frozen := a.State.Units[1].Context[0].Text
	if err := a.ensureUnits(); err != nil {
		t.Fatal(err)
	}
	if len(a.State.Units) != 2 || a.State.Units[1].Context[0].Text != frozen {
		t.Fatal("units changed on replay")
	}
}

func TestMarkdownChangedRemovedAndUTF8Passages(t *testing.T) {
	a, p := fixture(t)
	file := filepath.Join(p, "note.md")
	os.WriteFile(file, []byte("# Orchid\n\nPickup Friday.\n\nBring tools."), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	if err := a.ensureUnits(); err != nil {
		t.Fatal(err)
	}
	before := len(a.State.Units)
	os.WriteFile(file, []byte("# Orchid\n\nPickup Thursday."), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	if err := a.ensureUnits(); err != nil {
		t.Fatal(err)
	}
	removed, changed := false, false
	for _, u := range a.State.Units[before:] {
		for _, p := range u.Targets {
			if p.Kind == "prior_text" {
				removed = true
			}
			if strings.Contains(p.Text, "Thursday") {
				changed = true
			}
		}
	}
	if !removed || !changed {
		t.Fatal("lost changed or removed text")
	}
	os.WriteFile(file, []byte(strings.Repeat("日本語", 3000)), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	if err := a.ensureUnits(); err != nil {
		t.Fatal(err)
	}
	for _, u := range a.State.Units {
		b, err := a.unitRequest(u)
		if err != nil {
			t.Fatal(err)
		}
		if len(b) > a.inputLimit() {
			t.Fatal("oversized request")
		}
	}
}

func TestContextExclusionBlocksSummary(t *testing.T) {
	a, p := fixture(t)
	a.Config.Sources[0].Kind = "claude"
	data := `{"type":"user","cwd":"` + p + `","message":{"role":"user","content":"The project name is Orchid."}}
{"type":"user","cwd":"` + p + `","message":{"role":"user","content":"Commitment: it launches Thursday."}}
`
	os.WriteFile(filepath.Join(p, "session.jsonl"), []byte(data), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	if err := a.Screen(); err != nil {
		t.Fatal(err)
	}
	if len(a.State.Selections) != 1 {
		t.Fatal("missing selected target")
	}
	a.Config.ExcludeText = []string{"Orchid"}
	if len(a.Read("senses:"+a.State.Selections[0].ID)) != 0 {
		t.Fatal("summary leaked excluded uncited context")
	}
}

func TestRescreenBeforeAndAfterAttempt(t *testing.T) {
	a, p := fixture(t)
	os.WriteFile(filepath.Join(p, "note.md"), []byte("Commitment: Orchid launches Thursday."), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	if err := a.Screen(); err != nil {
		t.Fatal(err)
	}
	first := a.State.Selections[0].ID
	if err := a.Rescreen(); err != nil {
		t.Fatal(err)
	}
	if len(a.State.Selections) != 1 || a.State.Selections[0].ID == first || len(a.State.Assessments) != 2 {
		t.Fatal("pending assessment was not replaced")
	}
	a.State.Selections[0].Batch = []byte(`{"key":"frozen"}`)
	frozen := a.State.Selections[0].ID
	if err := a.Rescreen(); err != nil {
		t.Fatal(err)
	}
	if len(a.State.Selections) != 1 || a.State.Selections[0].ID != frozen || len(a.State.Assessments) != 3 {
		t.Fatal("attempted addition changed during rescreen")
	}
}
