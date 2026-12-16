package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type feedReader struct {
	page Page
	fail bool
}

func TestRegisteredNonFileFeedResumesInFreshReader(t *testing.T) {
	const kind = "feed-fixture"
	readerFactories[kind] = func(s Source) (Reader, error) { return resumedFeed{}, nil }
	defer delete(readerFactories, kind)
	c := Config{Sources: []Source{{ID: "feed", Kind: kind, Scope: "collection:synthetic", Screen: true, Deliver: true}}, Mode: "local", Screener: []string{"/usr/bin/python3", "../../../testdata/screener.py"}}
	root := filepath.Join(t.TempDir(), "data")
	a, err := Open(root, c)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.Collect(); err != nil {
		t.Fatal(err)
	}
	a.Close()
	b, err := Open(root, c)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err = b.Collect(); err != nil {
		t.Fatal(err)
	}
	if len(b.State.Observations) != 1 || b.State.AdapterCheckpoint["feed"] != "done" {
		t.Fatal("fresh factory lost checkpoint or overlap deduplication")
	}
	if err = b.Screen(); err != nil {
		t.Fatal(err)
	}
	if len(b.State.Selections) != 1 {
		t.Fatal("non-file feed missed common screener")
	}
}

type resumedFeed struct{}

func (resumedFeed) Next(_ context.Context, after Checkpoint, _ Budget) (Page, error) {
	candidate := Candidate{Occurrence: "revision-1", PolicyKnown: true, Observation: Observation{Object: "object", Kind: "message", Actor: "service", Text: "Commitment: feed observation"}}
	if after == "" {
		return Page{Candidates: []Candidate{candidate}, Next: "token-1", More: true}, nil
	}
	return Page{Candidates: []Candidate{candidate}, Next: "done"}, nil
}

func (f feedReader) Next(_ context.Context, _ Checkpoint, _ Budget) (Page, error) { return f.page, nil }
func TestNonFileAdapterReplayAndAtomicProgress(t *testing.T) {
	a, _ := fixture(t)
	s := a.Config.Sources[0]
	candidate := Candidate{Occurrence: "revision-1", PolicyKnown: true, Observation: Observation{Object: "document-1", Kind: "message", Actor: "service", Text: "Commitment: synthetic feed result"}}
	page := Page{Candidates: []Candidate{candidate}, Next: "page-2", More: true}
	if err := a.commitPage(s, "", page); err != nil {
		t.Fatal(err)
	}
	if a.State.AdapterCheckpoint[s.ID] != "page-2" || len(a.State.Observations) != 1 {
		t.Fatal("progress not atomic")
	}
	if err := a.commitPage(s, "page-2", Page{Candidates: page.Candidates, Next: "page-3"}); err != nil {
		t.Fatal(err)
	}
	if len(a.State.Observations) != 1 {
		t.Fatal("overlap duplicated revision")
	}
	candidate.Observation.Text = "changed under same ID"
	if err := a.commitPage(s, "page-3", Page{Candidates: []Candidate{candidate}, Next: "bad"}); err == nil {
		t.Fatal("conflict accepted")
	}
	if a.State.AdapterCheckpoint[s.ID] != "page-3" {
		t.Fatal("conflict advanced checkpoint")
	}
	if err := a.commitPage(s, "page-3", Page{Next: "page-3", More: true}); err == nil {
		t.Fatal("no-progress page accepted")
	}
	if err := a.Screen(); err != nil {
		t.Fatal(err)
	}
	if len(a.State.Selections) != 1 {
		t.Fatal("nonfile source used another screening path")
	}
}

func TestSessionAppendRewriteTailAndMalformed(t *testing.T) {
	a, p := fixture(t)
	a.Config.Sources[0].Kind = "claude"
	first := `{"type":"user","uuid":"a","cwd":"` + p + `","message":{"role":"user","content":"first"}}` + "\n"
	second := strings.ReplaceAll(first, `"first"`, `"second"`)
	file := filepath.Join(p, "session.jsonl")
	os.WriteFile(file, []byte(first), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(file, []byte(first+second+`{"unfinished"`), 0600)
	if err := a.Collect(); err == nil {
		t.Fatal("tail gap missing")
	}
	if len(a.State.Observations) != 2 {
		t.Fatal("complete prefix not collected")
	}
	replacement := strings.ReplaceAll(second, `"second"`, `"replacement"`)
	os.WriteFile(file, []byte(first+replacement), 0600)
	if err := a.Collect(); err == nil {
		t.Fatal("rewrite gap missing")
	}
	if len(a.State.Observations) != 3 {
		t.Fatal("unchanged prefix duplicated")
	}
	os.WriteFile(file, []byte(first+replacement+strings.ReplaceAll(first, `"first"`, `"third"`)), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	if len(a.State.Observations) != 4 {
		t.Fatal("append after rewrite duplicated retained prefix")
	}
	os.WriteFile(file, []byte(first+replacement+"bad-json\n"), 0600)
	if err := a.Collect(); err == nil {
		t.Fatal("malformed record accepted")
	}
	if len(a.State.Observations) != 4 {
		t.Fatal("malformed record changed checkpoint")
	}
}

func TestCollectionBudgetFairness(t *testing.T) {
	a, p := fixture(t)
	a.Config.CollectFiles = 1
	for _, n := range []string{"a", "b", "c"} {
		os.WriteFile(filepath.Join(p, n+".md"), []byte(n), 0600)
	}
	for i := 0; i < 4; i++ {
		if err := a.Collect(); err != nil {
			t.Fatal(err)
		}
		if !a.State.CollectionLimited["notes"] {
			t.Fatal("budget stop was not visible")
		}
	}
	if len(a.State.Observations) != 3 {
		t.Fatal("budget starved later files")
	}
}

func TestRemoteGrantsCoverEveryContextCategory(t *testing.T) {
	a, p := fixture(t)
	a.Config.Mode = "remote"
	a.Config.AllowRemote = true
	os.WriteFile(filepath.Join(p, "note.md"), []byte("Commitment: explicit grants"), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	if err := a.Screen(); err == nil {
		t.Fatal("synthetic flag bypassed source categories")
	}
	a.Config.Sources[0].RemoteCategories = []string{"document"}
	if err := a.Screen(); err != nil {
		t.Fatal(err)
	}
	if len(a.State.Selections) != 1 {
		t.Fatal("granted source did not screen")
	}
}

func TestNativeLineageAndIntentionalReasoningOmission(t *testing.T) {
	a, p := fixture(t)
	a.Config.Sources[0].Kind = "claude"
	root := `{"type":"user","uuid":"native-shared","parentUuid":"parent","cwd":"` + p + `","message":{"role":"user","content":"shared context"}}` + "\n"
	child := strings.ReplaceAll(root, `"parentUuid"`, `"isSidechain":true,"parentUuid"`)
	os.WriteFile(filepath.Join(p, "a.jsonl"), []byte(root), 0600)
	os.WriteFile(filepath.Join(p, "b.jsonl"), []byte(child+`{"type":"assistant","cwd":"`+p+`","message":{"role":"assistant","content":[{"type":"thinking","thinking":"private-unrecorded"},{"type":"text","text":"public conclusion"}]}}`+"\n"), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	inherited := false
	for _, o := range a.State.Observations {
		inherited = inherited || o.Inherited
		if strings.Contains(o.Text, "private-unrecorded") {
			t.Fatal("stored private reasoning")
		}
	}
	if !inherited || a.State.Omissions["notes:private_reasoning"] != 1 {
		t.Fatal("lost lineage or omission accounting")
	}
}
