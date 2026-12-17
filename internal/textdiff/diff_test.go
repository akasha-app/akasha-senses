package textdiff

import (
	"fmt"
	"strings"
	"testing"
)

func TestUnifiedReportsOnlyChangedLinesWithContext(t *testing.T) {
	before := "# Plan\n\nProofs use blue paper.\nPickup on Friday.\n"
	after := "# Plan\n\nProofs use blue paper.\nPickup on Thursday.\n"
	want := "@@ -1,4 +1,4 @@\n # Plan\n \n Proofs use blue paper.\n-Pickup on Friday.\n+Pickup on Thursday.\n"
	if got := Unified(before, after); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestUnifiedIsEmptyForIdenticalLines(t *testing.T) {
	if got := Unified("a\nb\n", "a\nb"); got != "" {
		t.Fatalf("expected no hunks, got %q", got)
	}
}

func TestUnifiedSeparatesDistantChangesIntoHunks(t *testing.T) {
	var lines []string
	for i := 1; i <= 30; i++ {
		lines = append(lines, fmt.Sprint("line ", i))
	}
	before := strings.Join(lines, "\n")
	lines[1] = "changed 2"
	lines[27] = "changed 28"
	got := Unified(before, strings.Join(lines, "\n"))
	if strings.Count(got, "@@ -") != 2 {
		t.Fatalf("expected two hunks, got\n%s", got)
	}
	if !strings.Contains(got, "@@ -1,5 +1,5 @@\n") || !strings.Contains(got, "@@ -25,6 +25,6 @@\n") {
		t.Fatalf("unexpected hunk ranges\n%s", got)
	}
}

func TestUnifiedHandlesCreationAndRemovalOfAllLines(t *testing.T) {
	if got := Unified("", "a\nb\n"); got != "@@ -0,0 +1,2 @@\n+a\n+b\n" {
		t.Fatalf("unexpected creation diff %q", got)
	}
	if got := Unified("a\n", ""); got != "@@ -1,1 +0,0 @@\n-a\n" {
		t.Fatalf("unexpected removal diff %q", got)
	}
}

func TestUnifiedStaysBoundedWhenNoLinesAreShared(t *testing.T) {
	before := strings.Repeat("a\n", 10000)
	after := strings.Repeat("b\n", 10000)
	got := Unified(before, after)
	if strings.Count(got, "\n-a") != 10000 || strings.Count(got, "\n+b") != 10000 {
		t.Fatalf("expected every line replaced")
	}
}
