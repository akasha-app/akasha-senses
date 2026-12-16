package runner

import (
	"context"
	"fmt"
	"github.com/akasha-app/akasha-senses/internal/config"
	"os"
	"path/filepath"
	"testing"
)

func TestSingleCallPassRotatesSourcesDespiteBacklog(t *testing.T) {
	provider := &classifier{}
	r, c, input, root := fixture(t, provider)
	r.Close()
	c.Sources[0].Kind = "markdown"
	c.Sources[0].ID = "notes"
	other := t.TempDir()
	c.Sources = append(c.Sources, config.Source{ID: "z-fresh", Kind: "markdown", Root: other, Collect: true, Normalize: true, Screen: true})
	c.Screening.MaxCalls = 1
	c.Screening.Documents = 1
	c.Screening.Workers = 1
	r, err := Open(root, c, provider)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for i := 0; i < 20; i++ {
		os.WriteFile(filepath.Join(input, fmt.Sprintf("%02d.md", i)), []byte("Use white for old exhibition."), 0600)
	}
	os.WriteFile(filepath.Join(other, "new.md"), []byte("Use white for fresh exhibition."), 0600)
	for _, stage := range []func(context.Context) error{r.Collect, r.Normalize, func(ctx context.Context) error { return r.Screen(ctx, false) }, func(ctx context.Context) error { return r.Screen(ctx, false) }} {
		if err := stage(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	found := false
	for _, request := range provider.requests {
		for _, d := range request.Documents {
			for _, b := range d.Blocks {
				if b.Text == "Use white for fresh exhibition." {
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatal("old backlog starved the other source")
	}
}
