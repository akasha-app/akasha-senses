package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRelativeNestedToolPathDeniesCallAndResult(t *testing.T) {
	a, p := fixture(t)
	a.Config.Sources[0].Kind = "claude"
	data, _ := os.ReadFile("../../../testdata/claude.jsonl")
	data = []byte(strings.ReplaceAll(string(data), "/synthetic/project", p))
	a.Config.ExcludePaths = []string{filepath.Join(p, "plan.md")}
	os.WriteFile(filepath.Join(p, "session.jsonl"), data, 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	if len(a.State.Observations) != 1 {
		t.Fatal("relative excluded path leaked call or result")
	}
}

func TestExecutionModeCannotRelabelOldCommandDuringRun(t *testing.T) {
	a, p := fixture(t)
	a.Config.Mode = "remote"
	a.Config.Sources[0].RemoteCategories = []string{"document"}
	os.WriteFile(filepath.Join(p, "one.md"), []byte("Commitment: one"), 0600)
	os.WriteFile(filepath.Join(p, "two.md"), []byte("Commitment: two"), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(t.TempDir(), "config.json")
	code := `import json,sys
r=json.load(sys.stdin)
p=sys.argv[1]
c=json.load(open(p));c['mode']='local';c['screener']=['/usr/bin/false'];json.dump(c,open(p,'w'))
json.dump({'version':1,'selections':[]},sys.stdout)
`
	a.Config.Screener = []string{"/usr/bin/python3", "-c", code, cfg}
	b, _ := json.Marshal(a.Config)
	os.WriteFile(cfg, b, 0600)
	a.ConfigPath = cfg
	if err := a.Screen(); err == nil {
		t.Fatal("mode change relabeled an old executable")
	}
	if len(a.State.Assessments) != 0 {
		t.Fatal("admitted response after execution policy changed")
	}
}

func TestDeclaredPathLiteralInsideNestedArguments(t *testing.T) {
	a, _ := fixture(t)
	a.Config.ExcludePaths = []string{"/private/restricted"}
	for _, text := range []string{`{"cmd":"cat /private/restricted/key"}`, `{"result":{"text":"/private/restricted/key"}}`} {
		if a.eligible(Observation{Source: "notes", Text: text}) {
			t.Fatal("nested excluded path literal accepted")
		}
	}
}

func TestContentRuleDecodesNestedJSONAndMetadata(t *testing.T) {
	a, _ := fixture(t)
	a.Config.ExcludeText = []string{"EXPERIMENT-SECRET"}
	for _, o := range []Observation{
		{Source: "notes", Text: `{"nested":{"token":"EXPERIMENT-\u0053ECRET"}}`},
		{Source: "notes", Text: "permitted text", SourceTime: "EXPERIMENT-SECRET"},
	} {
		if a.eligible(o) {
			t.Fatal("decoded content or metadata bypassed content denial")
		}
	}
}

func TestUnsupportedNestedToolPayloadIsNotForwarded(t *testing.T) {
	a, p := fixture(t)
	a.Config.Sources[0].Kind = "claude"
	data := `{"type":"assistant","cwd":"` + p + `","message":{"role":"assistant","content":[{"type":"tool_use","id":"call","name":"Read","input":{}}]}}` + "\n" +
		`{"type":"user","cwd":"` + p + `","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"call","content":[{"type":"text","text":"visible"},{"type":"image","source":{"data":"unsupported-binary"}}]}]}}` + "\n"
	os.WriteFile(filepath.Join(p, "session.jsonl"), []byte(data), 0600)
	if err := a.Collect(); err == nil {
		t.Fatal("unsupported nested result not reported")
	}
	for _, o := range a.State.Observations {
		if strings.Contains(o.Text, "unsupported-binary") {
			t.Fatal("unsupported payload persisted")
		}
	}
}
