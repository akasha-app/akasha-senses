package runner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBulkTenThousandTargets(t *testing.T) {
	if testing.Short() {
		t.Skip("bulk workload")
	}
	provider := &classifier{}
	r, c, input, root := fixture(t, provider)
	r.Close()
	c.Sources[0].ID = "notes"
	c.Sources[0].Kind = "markdown"
	c.Storage.QuotaBytes = 1 << 30
	r, err := Open(root, c, provider)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	const count = 10000
	for i := 0; i < count; i++ {
		text := fmt.Sprintf("Routine acknowledgment %d.", i)
		if i%2 == 0 {
			text = fmt.Sprintf("Use white for exhibition %d.", i)
		}
		if err := os.WriteFile(filepath.Join(input, fmt.Sprintf("%05d.md", i)), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	started := time.Now()
	collectionPasses := 0
	for {
		if err := r.Collect(ctx); err != nil {
			t.Fatal(err)
		}
		collectionPasses++
		status, _ := r.Status()
		if status["raw"] == count {
			break
		}
		if collectionPasses > 30 {
			t.Fatalf("collection made insufficient progress: %v", status)
		}
	}
	collectionTime := time.Since(started)
	started = time.Now()
	normalizationPasses := 0
	for {
		if err := r.Normalize(ctx); err != nil {
			t.Fatal(err)
		}
		normalizationPasses++
		status, _ := r.Status()
		if status["normalized"] == count {
			break
		}
		if normalizationPasses > 30 {
			t.Fatalf("normalization stalled: %v", status)
		}
	}
	normalizationTime := time.Since(started)
	started = time.Now()
	screenPasses := 0
	for {
		if err := r.Screen(ctx, false); err != nil {
			t.Fatal(err)
		}
		screenPasses++
		status, _ := r.Status()
		if status["kept"]+status["dropped"] == count {
			if status["kept"] != count/2 || status["dropped"] != count/2 {
				t.Fatalf("lost decisions: %v", status)
			}
			break
		}
		if screenPasses > 30 {
			t.Fatalf("screening stalled: %v", status)
		}
	}
	if len(provider.requests) >= count/2 {
		t.Fatal("bulk screening did not batch independent documents")
	}
	t.Logf("mechanical provider only: targets=%d collection_passes=%d normalization_passes=%d screening_passes=%d requests=%d collection=%s normalization=%s screening=%s", count, collectionPasses, normalizationPasses, screenPasses, len(provider.requests), collectionTime, normalizationTime, time.Since(started))
	before := len(provider.requests)
	if err := r.Screen(ctx, false); err != nil {
		t.Fatal(err)
	}
	if len(provider.requests) != before {
		t.Fatal("completed bulk work was sent again")
	}
}
