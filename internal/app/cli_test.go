package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func run(t *testing.T, args ...string) (map[string]any, error) {
	t.Helper()
	var out bytes.Buffer
	if err := Run(args, &out); err != nil {
		return nil, err
	}
	var result map[string]any
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("output is not one JSON object: %q", out.String())
	}
	return result, nil
}

func setup(t *testing.T) (root, notes string) {
	t.Helper()
	dir := t.TempDir()
	root, notes = filepath.Join(dir, "data"), filepath.Join(dir, "notes")
	os.MkdirAll(filepath.Join(root, "senses"), 0700)
	os.MkdirAll(notes, 0700)
	t.Setenv("AKASHA_DATA", root)
	return root, notes
}

func TestAnAgentReadsAndAcknowledgesChanges(t *testing.T) {
	root, notes := setup(t)
	if _, err := run(t, "changes"); !errors.Is(err, ErrMissingConfig) {
		t.Fatalf("expected missing_config, got %v", err)
	}
	config := `{"version":1,"sources":[{"id":"studio","kind":"markdown","root":"` + notes + `"}]}`
	os.WriteFile(filepath.Join(root, "senses", "sources.json"), []byte(config), 0600)
	if _, err := run(t, "sync"); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(notes, "px17.md"), []byte("Pickup on Thursday.\n"), 0600)

	page, err := run(t, "changes", "--limit", "10")
	if err != nil {
		t.Fatal(err)
	}
	changes := page["changes"].([]any)
	if len(changes) != 1 || page["consumer"] != "default" || page["more"] != false {
		t.Fatalf("unexpected page %v", page)
	}
	seq := changes[0].(map[string]any)["seq"].(float64)

	acked, err := run(t, "ack", "--consumer", "default", "1")
	if err != nil || acked["acked"].(float64) != seq {
		t.Fatalf("unexpected acknowledgment %v %v", acked, err)
	}
	page, _ = run(t, "changes", "--no-sync")
	if len(page["changes"].([]any)) != 0 {
		t.Fatalf("acknowledged changes must not return: %v", page)
	}
	status, err := run(t, "status")
	if err != nil || len(status["sources"].([]any)) != 1 {
		t.Fatalf("unexpected status %v %v", status, err)
	}
}

func TestInvalidInvocationsFailWithCodes(t *testing.T) {
	root, _ := setup(t)
	os.WriteFile(filepath.Join(root, "senses", "sources.json"), []byte(`{"version":9}`), 0600)
	cases := []struct {
		args []string
		want error
	}{
		{nil, ErrUsage},
		{[]string{"collect"}, ErrUsage},
		{[]string{"ack"}, ErrUsage},
		{[]string{"changes", "--limit", "0"}, ErrUsage},
		{[]string{"changes"}, ErrInvalidConfig},
	}
	for _, c := range cases {
		if _, err := run(t, c.args...); !errors.Is(err, c.want) {
			t.Errorf("%v: expected %v, got %v", c.args, c.want, err)
		}
	}
	t.Setenv("AKASHA_DATA", "relative")
	if _, err := run(t, "status"); !errors.Is(err, ErrInvalidDataRoot) {
		t.Fatalf("expected invalid_data_root, got %v", err)
	}
}

func TestInstallSkillsSkipsIdenticalFilesAndRefusesToOverwrite(t *testing.T) {
	dir := t.TempDir()
	first, err := run(t, "install", "skills", dir)
	if err != nil || len(first["installed"].([]any)) != 1 {
		t.Fatalf("unexpected install %v %v", first, err)
	}
	again, err := run(t, "install", "skills", dir)
	if err != nil || len(again["installed"].([]any)) != 0 {
		t.Fatalf("identical files must be skipped: %v %v", again, err)
	}
	os.WriteFile(filepath.Join(dir, "akasha-senses", "SKILL.md"), []byte("edited"), 0644)
	if _, err := run(t, "install", "skills", dir); !errors.Is(err, ErrSkillConflict) {
		t.Fatalf("expected skill_conflict, got %v", err)
	}
}

func TestCodeHidesUnexpectedMessages(t *testing.T) {
	if Code(errors.New("/private/path: secret")) != "failed" || Code(ErrUsage) != "usage" {
		t.Fatal("unexpected codes")
	}
}
