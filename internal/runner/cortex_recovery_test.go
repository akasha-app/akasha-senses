package runner

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestRealCortexLostReceiptReplaysFrozenBytes(t *testing.T) {
	cortex := os.Getenv("SENSES_TEST_CORTEX")
	if cortex == "" {
		t.Skip("set SENSES_TEST_CORTEX")
	}
	r, c, input, root := fixture(t, nil)
	r.Close()
	c.Sources[0].ID = "notes"
	c.Sources[0].Kind = "markdown"
	c.Screening.Default = "keep"
	c.Screening.Attempts = 1
	marker := filepath.Join(t.TempDir(), "receipt-lost")
	wrapper := filepath.Join(t.TempDir(), "cortex-wrapper")
	program := "#!/usr/bin/python3\nimport os,sys,subprocess\nfrom pathlib import Path\nactual=" + strconv.Quote(cortex) + "\nmarker=Path(" + strconv.Quote(marker) + ")\nif sys.argv[1]=='mutate' and not marker.exists():\n result=subprocess.run([actual,*sys.argv[1:]],input=sys.stdin.buffer.read(),capture_output=True)\n if result.returncode==0: marker.write_text('committed')\n sys.exit(1)\nos.execv(actual,[actual,*sys.argv[1:]])\n"
	if err := os.WriteFile(wrapper, []byte(program), 0700); err != nil {
		t.Fatal(err)
	}
	c.Delivery.Cortex = wrapper
	r, err := Open(root, c, nil)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(input, "plan.md"), []byte("Use <white> paper for the exhibition.\n"), 0600)
	for _, stage := range []func(context.Context) error{r.Collect, r.Normalize, func(ctx context.Context) error { return r.Screen(ctx, false) }, r.Export} {
		if err := stage(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Ingest(context.Background()); err == nil {
		t.Fatal("lost receipt was reported complete")
	}
	before, _ := r.Publications()
	if len(before) != 1 || before[0].State != "unknown" || len(before[0].Batch) == 0 {
		t.Fatalf("unknown operation not frozen: %#v", before)
	}
	frozen := string(before[0].Batch)
	r.Close()
	r, err = Open(root, c, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := r.Ingest(context.Background()); err == nil {
		t.Fatal("exhausted operation retried without a new attempt window")
	}
	if err := r.Retry(before[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := r.Ingest(context.Background()); err != nil {
		pubs, _ := r.Publications()
		probe := exec.Command(cortex, "mutate", "--connect", c.Delivery.Connect)
		probe.Env = append(os.Environ(), "AKASHA_DATA="+root)
		probe.Stdin = strings.NewReader(frozen)
		output, probeErr := probe.CombinedOutput()
		t.Fatalf("%v; publications=%+v; replay=%s (%v)", err, pubs, output, probeErr)
	}
	after, _ := r.Publications()
	if after[0].State != "delivered" || string(after[0].Batch) != frozen || !strings.Contains(string(after[0].Receipt), `"applied":false`) {
		t.Fatalf("replay did not use exact accepted operation: %#v", after)
	}
	process := exec.Command(cortex, "inspect")
	process.Env = append(os.Environ(), "AKASHA_DATA="+root)
	process.Stdin = strings.NewReader(`{"aggregate":"count","type":"memory"}`)
	output, err := process.Output()
	if err != nil {
		t.Fatal(err)
	}
	var count struct{ Count int }
	if json.Unmarshal(output, &count) != nil || count.Count != 1 {
		t.Fatalf("lost receipt duplicated a memory: %s", output)
	}
}
