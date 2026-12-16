package runner

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/akasha-app/akasha-senses/internal/model"
)

func TestReadCursorFreezesWindowAndRejectsForeignStore(t *testing.T) {
	r, c, input, root := fixture(t, nil)
	r.Close()
	c.Sources[0].Kind = "markdown"
	c.Sources[0].ID = "notes"
	r, err := Open(root, c, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for _, name := range []string{"a.md", "b.md"} {
		os.WriteFile(filepath.Join(input, name), []byte(name), 0600)
	}
	if err := r.Collect(context.Background()); err != nil {
		t.Fatal(err)
	}
	page, err := r.ReadPage("raw", "", 1)
	if err != nil || len(page.Items) != 1 || page.Complete {
		t.Fatalf("invalid first window: %v %v", page, err)
	}
	os.WriteFile(filepath.Join(input, "c.md"), []byte("late"), 0600)
	if err := r.Collect(context.Background()); err != nil {
		t.Fatal(err)
	}
	second, err := r.ReadPage("raw", page.Next, 100)
	if err != nil || len(second.Items) != 1 || !second.Complete {
		t.Fatalf("late input entered frozen window: %v %v", second, err)
	}
	third, err := r.ReadPage("raw", second.Next, 100)
	if err != nil || len(third.Items) != 1 {
		t.Fatalf("late input lost: %v %v", third, err)
	}
	var raw model.Raw
	json.Unmarshal(third.Items[0], &raw)
	if string(raw.Data) != "late" {
		t.Fatal("wrong next-window observation")
	}
	other, _, _, _ := fixture(t, nil)
	if _, err := other.ReadPage("raw", page.Next, 1); err == nil {
		t.Fatal("foreign cursor accepted")
	}
}
