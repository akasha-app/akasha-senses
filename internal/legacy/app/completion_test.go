package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestZeroByteTruncationStartsNewGeneration(t *testing.T) {
	a, p := fixture(t)
	a.Config.Sources[0].Kind = "claude"
	file := filepath.Join(p, "session.jsonl")
	data := `{"type":"user","cwd":"` + p + `","message":{"role":"user","content":"same text"}}` + "\n"
	os.WriteFile(file, []byte(data), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(file, nil, 0600)
	if err := a.Collect(); err == nil {
		t.Fatal("zero-byte truncation not reported")
	}
	os.WriteFile(file, []byte(data), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	if len(a.State.Observations) != 2 || a.State.Observations[1].Revision <= a.State.Observations[0].Revision {
		t.Fatal("observed discontinuity was lost")
	}
}

func TestIncompleteEnumerationCannotRemoveDocuments(t *testing.T) {
	a, p := fixture(t)
	dir := filepath.Join(p, "locked")
	os.Mkdir(dir, 0700)
	os.WriteFile(filepath.Join(dir, "note.md"), []byte("retained"), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0700)
	if err := a.Collect(); err == nil {
		t.Fatal("unreadable subtree returned success")
	}
	if len(a.State.Observations) != 1 {
		t.Fatal("incomplete enumeration emitted removal")
	}
}

func TestRebindingSourceScopeIsRejected(t *testing.T) {
	a, _ := fixture(t)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	a.Close()
	c := a.Config
	c.Sources = append([]Source{}, c.Sources...)
	c.Sources[0].Root = t.TempDir()
	if reopened, err := Open(a.Root, c); err == nil {
		reopened.Close()
		t.Fatal("source rebound to a different scope")
	}
}

func TestNativeFixtureMappingsExactly(t *testing.T) {
	for _, kind := range []string{"claude", "codex"} {
		t.Run(kind, func(t *testing.T) {
			a, p := fixture(t)
			a.Config.Sources[0].Kind = kind
			data, _ := os.ReadFile("../../../testdata/" + kind + ".jsonl")
			os.WriteFile(filepath.Join(p, "session.jsonl"), []byte(strings.ReplaceAll(string(data), "/synthetic/project", p)), 0600)
			if err := a.Collect(); err != nil {
				t.Fatal(err)
			}
			if len(a.State.Observations) != 3 {
				t.Fatal("wrong event count")
			}
			expectedKinds := []string{"message", "tool_call", "tool_result"}
			expectedActors := []string{"user-envelope", "assistant", "tool"}
			if kind == "codex" {
				expectedActors[0] = "unknown"
			}
			for i, o := range a.State.Observations {
				if o.Kind != expectedKinds[i] || o.Actor != expectedActors[i] {
					t.Fatalf("wrong attribution: %+v", o)
				}
				if i == 0 && o.Text != "Commitment: Frost launches Thursday" {
					t.Fatal("changed message")
				}
				if i > 0 && o.CallID != "call-1" {
					t.Fatal("lost call pairing")
				}
				if i == 2 && o.Text != "Frost checklist is ready" {
					t.Fatal("changed output")
				}
			}
		})
	}
}

func TestMarkdownChangeKeepsNearbySubjectAndExactSpans(t *testing.T) {
	a, p := fixture(t)
	file := filepath.Join(p, "note.md")
	os.WriteFile(file, []byte("Project: Orchid.\n\nPickup Friday."), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	a.ensureUnits()
	before := len(a.State.Units)
	os.WriteFile(file, []byte("Project: Orchid.\n\nPickup Thursday."), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	a.ensureUnits()
	for _, u := range a.State.Units[before:] {
		b, err := a.unitRequest(u)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), "Orchid") {
			t.Fatal("change lost its subject context")
		}
	}
}

func TestRemotePolicyHoldDoesNotStopGrantedSource(t *testing.T) {
	a, p := fixture(t)
	a.Config.Mode = "remote"
	other := filepath.Join(p, "other")
	os.Mkdir(other, 0700)
	a.Config.Sources[0].Root = filepath.Join(p, "first")
	os.Mkdir(a.Config.Sources[0].Root, 0700)
	os.WriteFile(filepath.Join(a.Config.Sources[0].Root, "note.md"), []byte("Commitment: withheld"), 0600)
	a.Config.Sources = append(a.Config.Sources, Source{ID: "granted", Kind: "markdown", Root: other, Screen: true, RemoteCategories: []string{"document"}})
	os.WriteFile(filepath.Join(other, "note.md"), []byte("Commitment: granted"), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	if err := a.Screen(); err == nil {
		t.Fatal("missing grant not reported")
	}
	if len(a.State.Selections) != 1 || !strings.Contains(a.State.Selections[0].Summary, "granted") {
		t.Fatal("policy hold blocked granted source")
	}
}

func TestUnknownDeliveryPermissionRevocationAndDestinationHold(t *testing.T) {
	a, p := fixture(t)
	os.WriteFile(filepath.Join(p, "note.md"), []byte("Commitment: guarded retry"), 0600)
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	if err := a.Screen(); err != nil {
		t.Fatal(err)
	}
	a.Config.Cortex = "/usr/bin/false"
	if err := a.Deliver(); err == nil {
		t.Fatal("unknown outcome not reported")
	}
	attempts := a.State.Selections[0].Attempts
	a.Clock = func() time.Time { return time.Now().Add(time.Minute) }
	a.Config.ExcludePaths = []string{p}
	if err := a.Deliver(); err != nil {
		t.Fatal(err)
	}
	if a.State.Selections[0].Attempts != attempts || len(a.Read("senses:"+a.State.Selections[0].ID)) != 0 {
		t.Fatal("revoked selection retried")
	}
	a.Config.ExcludePaths = nil
	a.Root = filepath.Join(t.TempDir(), "different")
	if err := a.Deliver(); err == nil {
		t.Fatal("destination changed silently")
	}
}

func TestRetryRepairPreservesFrozenIdentity(t *testing.T) {
	a, p := fixture(t)
	os.WriteFile(filepath.Join(p, "note.md"), []byte("Commitment: repair"), 0600)
	a.Collect()
	a.Screen()
	a.Config.Cortex = "/usr/bin/false"
	a.Deliver()
	before := a.State.Selections[0]
	if err := a.RetrySelection(before.ID); err != nil {
		t.Fatal(err)
	}
	after := a.State.Selections[0]
	if after.ID != before.ID || string(after.Batch) != string(before.Batch) || after.Attempts != 0 || after.Destination != before.Destination || after.Connect != before.Connect {
		t.Fatal("repair changed a frozen operation")
	}
}
