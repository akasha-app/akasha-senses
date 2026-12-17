package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/akasha-app/akasha-senses/internal/model"
)

func TestExportPolicyHoldAllowsOtherDocumentsAcrossRestart(t *testing.T) {
	for _, limit := range []int{1, 2} {
		t.Run(fmt.Sprintf("page_%d", limit), func(t *testing.T) {
			r, input, _ := progressMarkdown(t, false)
			r.Config.Runner.Publications = limit
			for i := 0; i < 3; i++ {
				if err := os.WriteFile(filepath.Join(input, fmt.Sprintf("%d.md", i)), []byte(fmt.Sprintf("Independent exhibition fact %d.", i)), 0600); err != nil {
					t.Fatal(err)
				}
			}
			progressStages(t, r.Collect, r.Normalize, func(ctx context.Context) error { return r.Screen(ctx, false) })
			rows, err := r.Store.Query("SELECT blocks.body FROM decisions JOIN blocks ON blocks.id=decisions.target ORDER BY document LIMIT ?", limit)
			if err != nil || len(rows) != limit {
				t.Fatal("missing fixture decisions", err, rows)
			}
			for _, row := range rows {
				var block model.Block
				if err := json.Unmarshal([]byte(row[0]), &block); err != nil {
					t.Fatal(err)
				}
				r.Config.Policy.ExcludeText = append(r.Config.Policy.ExcludeText, block.Text)
			}
			if err := r.Export(context.Background()); err == nil {
				t.Fatal("revoked evidence was not held")
			}
			root, c := r.Root(), r.Config
			r.Close()
			r, err = Open(root, c, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(r.Close)
			for i := 0; i < 3; i++ {
				if err := r.Export(context.Background()); err != nil {
					t.Logf("export pass %d: %v", i, err)
				}
			}
			pubs, err := r.Publications()
			if err != nil || len(pubs) != 3-limit {
				t.Fatalf("permitted documents blocked: publications=%d error=%v", len(pubs), err)
			}
			r.Config.Policy.ExcludeText = nil
			progressStages(t, r.Export, r.Export, r.Export, r.Export)
			resumed, err := r.Publications()
			if err != nil || len(resumed) != 3 {
				t.Fatalf("regrant did not resume exactly once: publications=%d error=%v", len(resumed), err)
			}
			for _, previous := range pubs {
				found := false
				for _, current := range resumed {
					if current.ID == previous.ID && current.Digest == previous.Digest && current.Path == previous.Path {
						found = true
					}
				}
				if !found {
					t.Fatal("resuming held work changed an existing publication")
				}
			}
		})
	}
}
