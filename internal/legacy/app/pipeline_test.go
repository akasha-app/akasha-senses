package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) (*App, string) {
	t.Helper()
	root := t.TempDir()
	input := filepath.Join(root, "input")
	if err := os.Mkdir(input, 0700); err != nil {
		t.Fatal(err)
	}
	a, err := Open(filepath.Join(root, "data"), Config{Sources: []Source{{ID: "notes", Kind: "markdown", Root: input, Screen: true, Deliver: true}}, Screener: []string{"/usr/bin/python3", "../../../testdata/screener.py"}, Mode: "local", Criteria: "Select commitments", Cortex: "akasha-cortex"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	return a, input
}

func TestMarkdownRevisionsAndRestart(t *testing.T) {
	a, p := fixture(t)
	for _, text := range []string{"A", "A", "B", "A"} {
		if err := os.WriteFile(filepath.Join(p, "note.md"), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		if err := a.Collect(); err != nil {
			t.Fatal(err)
		}
	}
	if len(a.State.Observations) != 3 {
		t.Fatalf("want A B A, got %d", len(a.State.Observations))
	}
	a.Close()
	b, err := Open(a.Root, a.Config)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err = b.Collect(); err != nil {
		t.Fatal(err)
	}
	if len(b.State.Observations) != 3 {
		t.Fatal("restart duplicated evidence")
	}
	if err = os.Remove(filepath.Join(p, "note.md")); err != nil {
		t.Fatal(err)
	}
	if err = b.Collect(); err != nil {
		t.Fatal(err)
	}
	if b.State.Observations[3].Kind != "removed" {
		t.Fatal("missing removal")
	}
}

func TestExclusionBlocksStoredEvidenceAndSelections(t *testing.T) {
	a, p := fixture(t)
	os.WriteFile(filepath.Join(p, "note.md"), []byte("Commitment: Frost launches Thursday"), 0600)
	os.WriteFile(filepath.Join(p, "secret.md"), []byte("never persist"), 0600)
	a.Config.ExcludePaths = []string{filepath.Join(p, "secret.md")}
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	if len(a.State.Observations) != 1 {
		t.Fatal("excluded file persisted")
	}
	if err := a.Screen(); err != nil {
		t.Fatal(err)
	}
	a.Config.ExcludePaths = []string{p}
	if len(a.Read("")) != 0 {
		t.Fatal("historical evidence leaked")
	}
	if err := a.Deliver(); err != nil {
		t.Fatal(err)
	}
	if a.State.Selections[0].Receipt != nil {
		t.Fatal("excluded selection delivered")
	}
}

func TestScreenValidationAndExplicitSkip(t *testing.T) {
	a, p := fixture(t)
	os.WriteFile(filepath.Join(p, "note.md"), []byte("Commitment: Frost launches Thursday"), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	if err := a.Screen(); err != nil {
		t.Fatal(err)
	}
	if len(a.State.Selections) != 1 {
		t.Fatal("no selection")
	}
	if err := a.Screen(); err != nil {
		t.Fatal(err)
	}
	if len(a.State.Selections) != 1 {
		t.Fatal("duplicate assessment")
	}
	for _, bad := range []string{
		`{"version":1,"selections":[{"summary":"x","citations":["foreign"]}]}`,
		`{"version":1,"version":1,"selections":[]}`,
		`{"version":1,"selections":[],"extra":1}`,
		`{"version":1,"selections":[]} trailing`,
	} {
		if _, err := validateResponse([]byte(bad), "p1"); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	if _, err := validateResponse([]byte(`{"version":1,"selections":[]}`), "p1"); err != nil {
		t.Fatal(err)
	}
}

func TestSessionAdaptersKeepCallsAndOutputs(t *testing.T) {
	for _, kind := range []string{"claude", "codex"} {
		t.Run(kind, func(t *testing.T) {
			a, p := fixture(t)
			a.Config.Sources[0].Kind = kind
			data, err := os.ReadFile("../../../testdata/" + kind + ".jsonl")
			if err != nil {
				t.Fatal(err)
			}
			data = []byte(strings.ReplaceAll(string(data), "/synthetic/project", p))
			os.WriteFile(filepath.Join(p, "session.jsonl"), data, 0600)
			if err = a.Collect(); err != nil {
				t.Fatal(err)
			}
			if len(a.State.Observations) != 3 {
				t.Fatalf("want message, call, output; got %+v", a.State.Observations)
			}
			joined, _ := json.Marshal(a.State.Observations)
			if !strings.Contains(string(joined), "tool_call") || !strings.Contains(string(joined), "tool_result") {
				t.Fatal("lost tool evidence")
			}
			if err = a.Collect(); err != nil {
				t.Fatal(err)
			}
			if len(a.State.Observations) != 3 {
				t.Fatal("duplicate session events")
			}
		})
	}
}

func TestReceiptMustMatchPreparedKey(t *testing.T) {
	for _, bad := range []string{`{}`, `{"key":"other","version":1,"applied":true}`, `{"key":"senses:x","version":1.5,"applied":true}`, `{"key":"senses:x","version":1}`} {
		if _, err := validateReceipt([]byte(bad), "senses:x"); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	if _, err := validateReceipt([]byte(`{"key":"senses:x","version":2,"applied":false}`), "senses:x"); err != nil {
		t.Fatal(err)
	}
}

func TestToolExclusionPropagatesToHistoricalResult(t *testing.T) {
	a, p := fixture(t)
	a.Config.Sources[0].Kind = "claude"
	data, err := os.ReadFile("../../../testdata/claude.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.ReplaceAll(string(data), "/synthetic/project", p))
	os.WriteFile(filepath.Join(p, "session.jsonl"), data, 0600)
	if err = a.Collect(); err != nil {
		t.Fatal(err)
	}
	a.Config.ExcludeText = []string{"plan.md"}
	for _, o := range a.Read("") {
		if o.Kind == "tool_call" || o.Kind == "tool_result" {
			t.Fatal("call exclusion did not block dependent result")
		}
	}
}

func TestInvalidModelLeavesWorkRetryable(t *testing.T) {
	a, p := fixture(t)
	os.WriteFile(filepath.Join(p, "note.md"), []byte("Commitment: retry this"), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	original := a.Config.Screener
	a.Config.Screener = []string{"/usr/bin/printf", `{"version":1,"selections":[{"summary":"x","citations":["invented"]}]}`}
	if err := a.Screen(); err == nil {
		t.Fatal("bad citation accepted")
	}
	if len(a.State.Assessments) != 0 || len(a.State.Selections) != 0 {
		t.Fatal("failure advanced screening")
	}
	a.Config.Screener = original
	if err := a.Screen(); err != nil {
		t.Fatal(err)
	}
	if len(a.State.Selections) != 1 {
		t.Fatal("retry failed")
	}
}

func TestSessionExclusionChecksWholePrefix(t *testing.T) {
	a, p := fixture(t)
	a.Config.Sources[0].Kind = "claude"
	denied := filepath.Join(p, "restricted")
	a.Config.ExcludePaths = []string{denied}
	data, err := os.ReadFile("../../../testdata/claude.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.ReplaceAll(string(data), "/synthetic/project", p))
	data = append(data, []byte(`{"type":"user","cwd":"`+denied+`","message":{"role":"user","content":"secret"}}`+"\n")...)
	os.WriteFile(filepath.Join(p, "session.jsonl"), data, 0600)
	if err = a.Collect(); err != nil {
		t.Fatal(err)
	}
	if len(a.State.Observations) != 0 {
		t.Fatal("session text persisted before complete exclusion check")
	}
}

func TestUnavailableSourceDoesNotPreventOtherCollection(t *testing.T) {
	a, p := fixture(t)
	os.WriteFile(filepath.Join(p, "note.md"), []byte("visible"), 0600)
	a.Config.Sources = append(a.Config.Sources, Source{ID: "unavailable", Kind: "markdown", Root: filepath.Join(p, "absent")})
	if err := a.Collect(); err == nil {
		t.Fatal("incomplete coverage returned success")
	}
	if len(a.State.Observations) != 1 || len(a.State.Gaps) == 0 {
		t.Fatal("failure stopped unrelated collection")
	}
}

func TestPolicyTightensWhileScreenerRuns(t *testing.T) {
	a, p := fixture(t)
	os.WriteFile(filepath.Join(p, "note.md"), []byte("Commitment: test policy recheck"), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(t.TempDir(), "config.json")
	code := `import json,sys
r=json.load(sys.stdin)
p=sys.argv[1]
c=json.load(open(p))
c['exclude_paths']=[sys.argv[2]]
json.dump(c,open(p,'w'))
json.dump({'version':1,'selections':[{'summary':'selected','citations':[r['passages'][0]['id']]}]},sys.stdout)
`
	a.Config.Screener = []string{"/usr/bin/python3", "-c", code, cfg, p}
	b, err := json.Marshal(a.Config)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(cfg, b, 0600)
	a.ConfigPath = cfg
	if err = a.Screen(); err != nil {
		t.Fatal(err)
	}
	if len(a.State.Assessments) != 0 || len(a.State.Selections) != 0 {
		t.Fatal("policy revoked during invocation was ignored")
	}
}

func TestSymlinkAndConcurrentWriterAreRejected(t *testing.T) {
	a, p := fixture(t)
	outside := filepath.Join(t.TempDir(), "outside.md")
	os.WriteFile(outside, []byte("must not read"), 0600)
	if err := os.Symlink(outside, filepath.Join(p, "link.md")); err != nil {
		t.Fatal(err)
	}
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	if len(a.State.Observations) != 0 {
		t.Fatal("followed a symlink")
	}
	if b, err := Open(a.Root, a.Config); err == nil {
		b.Close()
		t.Fatal("concurrent writer was allowed")
	}
	for _, root := range []string{"", "relative"} {
		if b, err := Open(root, a.Config); err == nil {
			b.Close()
			t.Fatal("invalid root accepted")
		}
	}
}
