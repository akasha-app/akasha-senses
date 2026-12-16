package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadWindowCursorAndConcurrentReader(t *testing.T) {
	a, p := fixture(t)
	for _, name := range []string{"a", "b"} {
		os.WriteFile(filepath.Join(p, name+".md"), []byte(name), 0600)
	}
	if err := a.Collect(); err != nil {
		t.Fatal(err)
	}
	reader, err := OpenReader(a.Root, a.Config)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	page, err := reader.ReadPage("", 1)
	if err != nil || len(page.Observations) != 1 || page.Complete {
		t.Fatal("first page", err)
	}
	os.WriteFile(filepath.Join(p, "c.md"), []byte("late discovery"), 0600)
	if err = a.Collect(); err != nil {
		t.Fatal(err)
	}
	fresh, err := OpenReader(a.Root, a.Config)
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	second, err := fresh.ReadPage(page.Next, 1)
	if err != nil || !second.Complete || len(second.Observations) != 1 {
		t.Fatal("window grew", err)
	}
	last, err := fresh.ReadPage(second.Next, 10)
	if err != nil || len(last.Observations) != 1 || last.Observations[0].Text != "late discovery" {
		t.Fatal("late evidence missing", err)
	}
	other, _ := fixture(t)
	if _, err = other.ReadPage(page.Next, 1); err == nil {
		t.Fatal("foreign cursor accepted")
	}
	if _, err = fresh.ReadPage(page.Next+"x", 1); err == nil {
		t.Fatal("tampered cursor accepted")
	}
	fresh.Config.ExcludePaths = []string{p}
	denied, err := fresh.ReadPage("", 1)
	if err != nil || len(denied.Observations) != 0 || !denied.Complete {
		t.Fatal("filtered cursor did not advance")
	}
}

func TestEmptyStoreCursorSurvivesNewReader(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data")
	c := Config{Sources: []Source{{ID: "notes", Kind: "markdown", Root: t.TempDir()}}}
	a, err := OpenReader(root, c)
	if err != nil {
		t.Fatal(err)
	}
	page, err := a.ReadPage("", 1)
	if err != nil {
		t.Fatal(err)
	}
	a.Close()
	b, err := OpenReader(root, c)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if _, err = b.ReadPage(page.Next, 1); err != nil {
		t.Fatal("empty store changed cursor identity", err)
	}
}
