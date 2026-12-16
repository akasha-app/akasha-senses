package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScreenRetryBudgetAndIndependentObjects(t *testing.T) {
	a, p := fixture(t)
	a.Config.MaxAttempts = 2
	os.WriteFile(filepath.Join(p, "bad.md"), []byte("broken"), 0600)
	os.WriteFile(filepath.Join(p, "good.md"), []byte("Commitment: keep working"), 0600)
	a.Config.Screener = []string{"/usr/bin/python3", "-c", `import json,sys
r=json.load(sys.stdin)
p=next(p for p in r['passages'] if p['role']=='target')
if p['text']=='broken': print('not JSON')
else: json.dump({'version':1,'selections':[{'summary':p['text'],'citations':[p['id']]}]},sys.stdout)
`}
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	if err := a.Screen(); err == nil {
		t.Fatal("failed unit did not fail stage")
	}
	if len(a.State.Selections) != 1 {
		t.Fatal("failed object blocked another object")
	}
	a.Clock = func() time.Time { return time.Now().Add(time.Minute) }
	if err := a.Screen(); err == nil {
		t.Fatal("invalid retry accepted")
	}
	attempts := a.State.Units[0].Attempts
	if err := a.Screen(); err == nil {
		t.Fatal("exhausted retry reported success")
	}
	if a.State.Units[0].Attempts != attempts || attempts != 2 {
		t.Fatal("retry budget not enforced")
	}
}

func TestAssociationReportRequiredBeyondReceipt(t *testing.T) {
	receipt := []byte(`{"key":"senses:q","version":1,"applied":true}`)
	if _, _, err := validateDelivery(receipt, "senses:q", "lexical"); err == nil {
		t.Fatal("receipt mistaken for completed association")
	}
	full := append(append([]byte{}, receipt...), []byte("\n"+`{"method":"lexical","version":2,"created":1,"pending":0,"processed":1}`)...)
	if _, _, err := validateDelivery(full, "senses:q", "lexical"); err != nil {
		t.Fatal(err)
	}
}

func TestTimeoutAndOversizedOutputDoNotCompleteAssessment(t *testing.T) {
	a, p := fixture(t)
	os.WriteFile(filepath.Join(p, "note.md"), []byte("Commitment: timeout"), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	a.Config.TimeoutSeconds = 1
	for _, code := range []string{`import time;time.sleep(5)`, `import sys;sys.stdout.write('x'*(2**21))`} {
		a.Config.Screener = []string{"/usr/bin/python3", "-c", code}
		if err := a.Screen(); err == nil {
			t.Fatal("failed process accepted")
		}
		if len(a.State.Assessments) != 0 {
			t.Fatal("failure acknowledged unit")
		}
	}
}

func TestScreenBudgetRotatesSources(t *testing.T) {
	a, p := fixture(t)
	a.Config.MaxItems = 1
	other := t.TempDir()
	a.Config.Sources = append(a.Config.Sources, Source{ID: "other", Kind: "markdown", Root: other, Screen: true})
	os.WriteFile(filepath.Join(p, "a.md"), []byte("Commitment: backlog one"), 0600)
	os.WriteFile(filepath.Join(p, "b.md"), []byte("Commitment: backlog two"), 0600)
	os.WriteFile(filepath.Join(other, "new.md"), []byte("Commitment: another source"), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := a.Screen(); err != nil {
			t.Fatal(err)
		}
	}
	if len(a.State.Selections) != 2 {
		t.Fatal("request budget not observed")
	}
	found := false
	for _, s := range a.State.Selections {
		o, _ := a.observation(s.Observation)
		found = found || o.Source == "other"
	}
	if !found {
		t.Fatal("backfill monopolized the model budget")
	}
}
