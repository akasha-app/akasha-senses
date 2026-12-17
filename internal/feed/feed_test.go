package feed

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/akasha-app/akasha-senses/internal/config"
	"github.com/akasha-app/akasha-senses/internal/storage"
)

type fixture struct {
	t      *testing.T
	dir    string
	data   string
	now    time.Time
	engine *Engine
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	f := &fixture{t: t, dir: dir, data: filepath.Join(dir, "data"), now: time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)}
	if err := os.Mkdir(f.data, 0700); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) path(rel string) string { return filepath.Join(f.dir, rel) }

func (f *fixture) write(rel, content string) {
	f.t.Helper()
	path := f.path(rel)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) appendTo(rel, content string) {
	f.t.Helper()
	file, err := os.OpenFile(f.path(rel), os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		f.t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.WriteString(content); err != nil {
		f.t.Fatal(err)
	}
}

// configure replaces DIR in the JSON configuration with the fixture directory.
func (f *fixture) configure(text string) {
	f.t.Helper()
	c, err := config.Parse([]byte(strings.ReplaceAll(text, "DIR", f.dir)))
	if err != nil {
		f.t.Fatal(err)
	}
	if f.engine == nil {
		store, err := storage.Open(f.data)
		if err != nil {
			f.t.Fatal(err)
		}
		f.t.Cleanup(store.Close)
		f.engine = &Engine{Store: store, Now: func() time.Time { return f.now }}
	}
	f.engine.Config = c
}

func (f *fixture) sync() []SourceResult {
	f.t.Helper()
	results, err := f.engine.Sync()
	if err != nil {
		f.t.Fatal(err)
	}
	return results
}

func (f *fixture) changes(consumer string) Page {
	f.t.Helper()
	page, err := f.engine.Changes(consumer, 100)
	if err != nil {
		f.t.Fatal(err)
	}
	return page
}

func (f *fixture) syncAndRead() []Change {
	f.t.Helper()
	f.sync()
	page := f.changes("default")
	if len(page.Changes) > 0 {
		if _, err := f.engine.Ack("default", page.Changes[len(page.Changes)-1].Seq); err != nil {
			f.t.Fatal(err)
		}
	}
	return page.Changes
}

func one(t *testing.T, changes []Change) Change {
	t.Helper()
	if len(changes) != 1 {
		t.Fatalf("expected one change, got %d: %+v", len(changes), changes)
	}
	return changes[0]
}

const notesConfig = `{"version":1,"sources":[{"id":"studio","kind":"markdown","root":"DIR/notes"}],"exclude":{"paths":["DIR/notes/private"],"text":["CLIENT-PRIVATE"]}}`

func TestFirstRunRecordsExistingNotesWithoutReportingThem(t *testing.T) {
	f := newFixture(t)
	f.write("notes/plan.md", "Proofs use blue paper.\n")
	f.configure(notesConfig)
	if got := f.syncAndRead(); len(got) != 0 {
		t.Fatalf("existing notes must not be reported on the first run: %+v", got)
	}
}

func TestBackfillReportsExistingNotesOnTheFirstRun(t *testing.T) {
	f := newFixture(t)
	f.write("notes/plan.md", "Proofs use blue paper.\n")
	f.configure(`{"version":1,"sources":[{"id":"studio","kind":"markdown","root":"DIR/notes","backfill":true}]}`)
	c := one(t, f.syncAndRead())
	if c.Change != Created || c.Text == nil || *c.Text != "Proofs use blue paper.\n" {
		t.Fatalf("unexpected backfill change %+v", c)
	}
}

func TestNoteEditsAreReportedAsDiffsOfTheChangedLines(t *testing.T) {
	f := newFixture(t)
	f.write("notes/px17.md", "# PX-17\n\nPickup on Friday.\n")
	f.configure(notesConfig)
	f.syncAndRead()

	f.write("notes/px17.md", "# PX-17\n\nPickup on Thursday.\n")
	c := one(t, f.syncAndRead())
	if c.Change != Updated || c.Entity != "px17.md" || c.Source != "studio" || c.Kind != "markdown" {
		t.Fatalf("unexpected change %+v", c)
	}
	if !strings.Contains(c.Diff, "-Pickup on Friday.\n+Pickup on Thursday.\n") || c.Text != nil {
		t.Fatalf("expected only a diff, got %+v", c)
	}
	if c.ObservedAt != "2026-12-18T09:00:00Z" {
		t.Fatalf("unexpected observation time %q", c.ObservedAt)
	}
}

func TestNewAndRemovedNotesAreReported(t *testing.T) {
	f := newFixture(t)
	f.write("notes/old.md", "old\n")
	f.configure(notesConfig)
	f.syncAndRead()

	f.write("notes/winter/show.md", "White paper for exhibition copies.\n")
	os.Remove(f.path("notes/old.md"))
	got := f.syncAndRead()
	if len(got) != 2 {
		t.Fatalf("expected creation and deletion, got %+v", got)
	}
	byEntity := map[string]Change{got[0].Entity: got[0], got[1].Entity: got[1]}
	if byEntity["winter/show.md"].Change != Created || byEntity["old.md"].Change != Deleted {
		t.Fatalf("unexpected changes %+v", got)
	}
}

func TestExcludedNotesAreNeitherReportedNorKept(t *testing.T) {
	f := newFixture(t)
	f.write("notes/client.md", "draft\n")
	f.configure(notesConfig)
	f.syncAndRead()

	f.write("notes/private/fees.md", "fee table\n")
	f.write("notes/client.md", "CLIENT-PRIVATE terms\n")
	if got := f.syncAndRead(); len(got) != 0 {
		t.Fatalf("excluded material must not be reported: %+v", got)
	}
	rows, _ := f.engine.Store.Query("SELECT COUNT(*) FROM snapshots WHERE body LIKE '%CLIENT-PRIVATE%' OR body LIKE '%fee table%'")
	if rows[0][0] != "0" {
		t.Fatal("excluded content must not be kept")
	}

	f.write("notes/client.md", "public terms\n")
	c := one(t, f.syncAndRead())
	if c.Change != Updated || c.Diff != "" || c.Text == nil || *c.Text != "public terms\n" {
		t.Fatalf("an update after excluded content must carry the whole text, got %+v", c)
	}
}

func TestUnreadableRootReportsAnErrorAndKeepsTheBaseline(t *testing.T) {
	f := newFixture(t)
	f.write("notes/a.md", "a\n")
	f.configure(notesConfig)
	f.syncAndRead()

	os.Rename(f.path("notes"), f.path("moved"))
	results := f.sync()
	if results[0].Error != ErrUnreadable {
		t.Fatalf("expected an unreadable error, got %+v", results)
	}
	os.Rename(f.path("moved"), f.path("notes"))
	if got := f.syncAndRead(); len(got) != 0 {
		t.Fatalf("a temporary failure must not report deletions or recreations: %+v", got)
	}
}

func TestLongTextIsTruncatedAtTheLimit(t *testing.T) {
	f := newFixture(t)
	f.configure(`{"version":1,"sources":[{"id":"studio","kind":"markdown","root":"DIR/notes"}],"max_text_bytes":8}`)
	os.MkdirAll(f.path("notes"), 0700)
	f.syncAndRead()
	f.write("notes/long.md", "あいうえお\n")
	c := one(t, f.syncAndRead())
	if !c.Truncated || *c.Text != "あい" {
		t.Fatalf("expected UTF-8 safe truncation, got %q truncated=%v", *c.Text, c.Truncated)
	}
}

const claudeLine = `{"type":"%s","cwd":"%s","timestamp":"%s","message":{"role":"%s","content":%s}}` + "\n"

func claude(role, cwd, ts, content string) string {
	return sprintf(claudeLine, role, cwd, ts, role, content)
}

func sprintf(format string, args ...string) string {
	for _, a := range args {
		format = strings.Replace(format, "%s", a, 1)
	}
	return format
}

func TestSessionsReportNewlyAppendedEntriesOnly(t *testing.T) {
	f := newFixture(t)
	f.write("claude/p/s1.jsonl", claude("user", "/studio", "t1", `"Proofs use blue paper."`))
	f.configure(`{"version":1,"sources":[{"id":"claude","kind":"claude","root":"DIR/claude"}]}`)
	f.syncAndRead()

	f.appendTo("claude/p/s1.jsonl", claude("user", "/studio", "t2", `"Use matte coating for PX-17."`)+claude("assistant", "/studio", "t3", `[{"type":"text","text":"Noted."},{"type":"tool_use","id":"c","name":"Bash","input":{}}]`))
	c := one(t, f.syncAndRead())
	if c.Change != Appended || c.Entity != "p/s1.jsonl" || c.Location != "/studio" {
		t.Fatalf("unexpected change %+v", c)
	}
	if len(c.Entries) != 2 || c.Entries[0].Text != "Use matte coating for PX-17." || c.Entries[1].Text != "Noted." {
		t.Fatalf("expected only the new messages, got %+v", c.Entries)
	}
}

func TestAnUnfinishedLastLineWaitsForTheNextRun(t *testing.T) {
	f := newFixture(t)
	f.write("claude/s.jsonl", "")
	f.configure(`{"version":1,"sources":[{"id":"claude","kind":"claude","root":"DIR/claude"}]}`)
	f.syncAndRead()

	line := claude("user", "/studio", "t1", `"Pickup moved."`)
	f.appendTo("claude/s.jsonl", line[:20])
	if got := f.syncAndRead(); len(got) != 0 {
		t.Fatalf("a partial line must not be reported: %+v", got)
	}
	f.appendTo("claude/s.jsonl", line[20:])
	c := one(t, f.syncAndRead())
	if c.Entries[0].Text != "Pickup moved." {
		t.Fatalf("unexpected entries %+v", c.Entries)
	}
}

func TestNewSessionsAreReportedFromTheirFirstEntry(t *testing.T) {
	f := newFixture(t)
	os.MkdirAll(f.path("claude"), 0700)
	f.configure(`{"version":1,"sources":[{"id":"claude","kind":"claude","root":"DIR/claude"}]}`)
	f.syncAndRead()
	f.write("claude/new.jsonl", claude("user", "/studio", "t1", `"Hello."`))
	if c := one(t, f.syncAndRead()); c.Entries[0].Text != "Hello." {
		t.Fatalf("unexpected change %+v", c)
	}
}

func TestSessionExclusionsAndEntryTypes(t *testing.T) {
	f := newFixture(t)
	f.write("claude/a.jsonl", "")
	f.write("claude/b.jsonl", "")
	f.configure(`{"version":1,"sources":[{"id":"claude","kind":"claude","root":"DIR/claude","entries":["message","tool_call","tool_result"]}],
		"exclude":{"paths":["/private"],"text":["CLIENT-PRIVATE"],"tools":["Read"]}}`)
	f.syncAndRead()

	f.appendTo("claude/a.jsonl", claude("user", "/private/x", "t1", `"secret plans"`))
	f.appendTo("claude/b.jsonl",
		claude("user", "/studio", "t1", `"CLIENT-PRIVATE fee"`)+
			claude("assistant", "/studio", "t2", `[{"type":"tool_use","id":"r","name":"Read","input":{"path":"x"}},{"type":"tool_use","id":"g","name":"Grep","input":{"q":"PX"}}]`)+
			claude("user", "/studio", "t3", `[{"type":"tool_result","tool_use_id":"r","content":"file body"},{"type":"tool_result","tool_use_id":"g","content":"PX-17"}]`))
	c := one(t, f.syncAndRead())
	if c.Entity != "b.jsonl" || len(c.Entries) != 2 || c.Entries[0].Tool != "Grep" || c.Entries[1].Text != "PX-17" {
		t.Fatalf("unexpected entries %+v", c.Entries)
	}
}

func TestSessionMessagesOnlyByDefault(t *testing.T) {
	f := newFixture(t)
	f.write("claude/s.jsonl", "")
	f.configure(`{"version":1,"sources":[{"id":"claude","kind":"claude","root":"DIR/claude"}]}`)
	f.syncAndRead()
	f.appendTo("claude/s.jsonl", claude("assistant", "/studio", "t1", `[{"type":"tool_use","id":"g","name":"Grep","input":{}}]`))
	if got := f.syncAndRead(); len(got) != 0 {
		t.Fatalf("tool calls must not be reported by default: %+v", got)
	}
}

func TestManyAppendedEntriesAreSplitIntoChanges(t *testing.T) {
	f := newFixture(t)
	f.write("claude/s.jsonl", "")
	f.configure(`{"version":1,"sources":[{"id":"claude","kind":"claude","root":"DIR/claude"}]}`)
	f.syncAndRead()
	var lines strings.Builder
	for range maxChunkEntries + 1 {
		lines.WriteString(claude("user", "/studio", "t", `"entry"`))
	}
	f.appendTo("claude/s.jsonl", lines.String())
	got := f.syncAndRead()
	if len(got) != 2 || len(got[0].Entries) != maxChunkEntries || len(got[1].Entries) != 1 || got[0].ID == got[1].ID {
		t.Fatalf("expected two chunks, got %d", len(got))
	}
}

func (f *fixture) emptyNotes() {
	f.t.Helper()
	os.MkdirAll(f.path("notes"), 0700)
	f.configure(notesConfig)
	f.sync()
}

func TestReadingDoesNotConsumeChanges(t *testing.T) {
	f := newFixture(t)
	f.emptyNotes()
	f.write("notes/a.md", "a\n")
	f.write("notes/b.md", "b\n")
	f.sync()
	first := f.changes("default")
	again := f.changes("default")
	if len(first.Changes) != 2 || len(again.Changes) != 2 || first.Changes[0].ID != again.Changes[0].ID {
		t.Fatalf("reading must return the same changes until acknowledged")
	}
	if _, err := f.engine.Ack("default", first.Changes[0].Seq); err != nil {
		t.Fatal(err)
	}
	if rest := f.changes("default"); len(rest.Changes) != 1 || rest.Changes[0].Seq != first.Changes[1].Seq {
		t.Fatalf("acknowledgment must move past acknowledged changes only: %+v", rest)
	}
	if other := f.changes("nightly"); len(other.Changes) != 2 {
		t.Fatal("each consumer must see every change")
	}
	if acked, _ := f.engine.Ack("default", 0); acked != first.Changes[0].Seq {
		t.Fatalf("a lower acknowledgment must not move the position back, got %d", acked)
	}
	if _, err := f.engine.Ack("default", 999); !errors.Is(err, ErrUnknownSequence) {
		t.Fatalf("acknowledging an unrecorded sequence must fail, got %v", err)
	}
	if _, err := f.engine.Changes("Bad Name", 10); !errors.Is(err, ErrInvalidConsumer) {
		t.Fatalf("expected an invalid consumer, got %v", err)
	}
}

func TestExpiredChangesAreReportedAsMissed(t *testing.T) {
	f := newFixture(t)
	f.emptyNotes()
	f.engine.Ack("default", 0)
	f.write("notes/a.md", "a\n")
	f.sync()
	f.now = f.now.Add(15 * 24 * time.Hour)
	f.write("notes/b.md", "b\n")
	f.sync()
	page := f.changes("default")
	if !page.Missed || len(page.Changes) != 1 || page.Changes[0].Entity != "b.md" {
		t.Fatalf("expected the expired change to be missed, got %+v", page)
	}
	if fresh := f.changes("fresh"); fresh.Missed {
		t.Fatal("a new consumer has missed nothing")
	}
}

func TestAVeryLongRetentionKeepsChanges(t *testing.T) {
	f := newFixture(t)
	f.configure(strings.Replace(notesConfig, `"version":1`, `"version":1,"retention_days":150000`, 1))
	os.MkdirAll(f.path("notes"), 0700)
	f.sync()
	f.write("notes/a.md", "a\n")
	f.sync()
	one(t, f.changes("default").Changes)
}

func TestChangingWhatASourceReadsStartsItOverQuietly(t *testing.T) {
	f := newFixture(t)
	f.write("notes/a.md", "a\n")
	f.write("other/b.md", "b\n")
	f.configure(notesConfig)
	f.syncAndRead()
	f.configure(strings.Replace(notesConfig, "DIR/notes\"", "DIR/other\"", 1))
	if got := f.syncAndRead(); len(got) != 0 {
		t.Fatalf("a new root must be taken as the baseline: %+v", got)
	}
}

func TestStatusReportsSourcesAndWaitingChanges(t *testing.T) {
	f := newFixture(t)
	f.emptyNotes()
	f.engine.Ack("default", 0)
	f.write("notes/a.md", "a\n")
	f.sync()
	status, err := f.engine.Status()
	if err != nil {
		t.Fatal(err)
	}
	if status.Sources[0].LastRun != "2026-12-18T09:00:00Z" || status.Consumers[0].Waiting != 1 {
		t.Fatalf("unexpected status %+v", status)
	}
}

func TestResultsOfForgottenCallsAreDroppedWhenToolsAreExcluded(t *testing.T) {
	f := newFixture(t)
	f.write("claude/s.jsonl", "")
	f.configure(`{"version":1,"sources":[{"id":"claude","kind":"claude","root":"DIR/claude","entries":["tool_result"]}],"exclude":{"tools":["Read"]}}`)
	f.syncAndRead()
	f.appendTo("claude/s.jsonl", claude("user", "/studio", "t1", `[{"type":"tool_result","tool_use_id":"unknown","content":"file body"}]`))
	if got := f.syncAndRead(); len(got) != 0 {
		t.Fatalf("a result whose tool is unknown may be an excluded tool's: %+v", got)
	}
}

func TestAnExclusionAddedLaterAlsoCoversTheKeptVersion(t *testing.T) {
	f := newFixture(t)
	f.write("notes/client.md", "CLIENT-PRIVATE terms\n")
	f.configure(`{"version":1,"sources":[{"id":"studio","kind":"markdown","root":"DIR/notes"}]}`)
	f.syncAndRead()
	f.configure(notesConfig)
	f.syncAndRead()
	rows, _ := f.engine.Store.Query("SELECT COUNT(*) FROM snapshots WHERE body LIKE '%CLIENT-PRIVATE%'")
	if rows[0][0] != "0" {
		t.Fatal("content matching a new exclusion must not stay kept")
	}
	f.write("notes/client.md", "public terms\n")
	c := one(t, f.syncAndRead())
	if strings.Contains(c.Diff, "CLIENT-PRIVATE") || c.Text == nil || *c.Text != "public terms\n" {
		t.Fatalf("an excluded earlier version must not appear in a diff: %+v", c)
	}
}

func TestARecreatedNoteIsReportedAgainWithANewIdentity(t *testing.T) {
	f := newFixture(t)
	f.emptyNotes()
	f.write("notes/a.md", "a\n")
	created := one(t, f.syncAndRead())
	os.Remove(f.path("notes/a.md"))
	one(t, f.syncAndRead())
	f.write("notes/a.md", "a\n")
	again := one(t, f.syncAndRead())
	if again.Change != Created || again.ID == created.ID {
		t.Fatalf("a recreation is a new change: %+v", again)
	}
}

func TestExclusionsAddedLaterAlsoApplyToRecordedChanges(t *testing.T) {
	f := newFixture(t)
	f.emptyNotes()
	f.configure(`{"version":1,"sources":[{"id":"studio","kind":"markdown","root":"DIR/notes"}]}`)
	f.write("notes/fees.md", "CLIENT-PRIVATE fee\n")
	f.write("notes/public.md", "hello\n")
	f.write("notes/private/plan.md", "plan\n")
	f.sync()
	f.configure(notesConfig)
	page, err := f.engine.Changes("default", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Changes) != 1 || page.Changes[0].Entity != "public.md" {
		t.Fatalf("recorded changes matching a current exclusion must not be returned: %+v", page.Changes)
	}
}

func TestExcludingAPathIsNotReportedAsDeletion(t *testing.T) {
	f := newFixture(t)
	f.write("notes/private/plan.md", "plan\n")
	f.configure(`{"version":1,"sources":[{"id":"studio","kind":"markdown","root":"DIR/notes"}]}`)
	f.syncAndRead()
	f.configure(notesConfig)
	if got := f.syncAndRead(); len(got) != 0 {
		t.Fatalf("an excluded note still exists: %+v", got)
	}
}

func TestAnUnreadableSessionDirectoryKeepsItsPosition(t *testing.T) {
	f := newFixture(t)
	f.write("claude/p/s.jsonl", claude("user", "/studio", "t1", `"old message"`))
	f.configure(`{"version":1,"sources":[{"id":"claude","kind":"claude","root":"DIR/claude"}]}`)
	f.syncAndRead()
	os.Chmod(f.path("claude/p"), 0)
	f.syncAndRead()
	os.Chmod(f.path("claude/p"), 0700)
	if got := f.syncAndRead(); len(got) != 0 {
		t.Fatalf("entries reported before must not return after a temporary failure: %+v", got)
	}
}

func TestAConsumerThatReadButNeverAcknowledgedIsToldOfExpiry(t *testing.T) {
	f := newFixture(t)
	f.emptyNotes()
	f.write("notes/a.md", "a\n")
	f.sync()
	if page := f.changes("nightly"); len(page.Changes) != 1 {
		t.Fatalf("unexpected page %+v", page)
	}
	f.now = f.now.Add(15 * 24 * time.Hour)
	f.sync()
	if page := f.changes("nightly"); !page.Missed {
		t.Fatalf("a change read but not acknowledged expired: %+v", page)
	}
}

func TestEntriesFromDifferentWorkingDirectoriesAreSeparateChanges(t *testing.T) {
	f := newFixture(t)
	f.write("claude/s.jsonl", "")
	f.configure(`{"version":1,"sources":[{"id":"claude","kind":"claude","root":"DIR/claude"}]}`)
	f.syncAndRead()
	f.appendTo("claude/s.jsonl", claude("user", "/private/x", "t1", `"secret plan"`)+claude("user", "/studio", "t2", `"public plan"`))
	f.sync()
	f.configure(`{"version":1,"sources":[{"id":"claude","kind":"claude","root":"DIR/claude"}],"exclude":{"paths":["/private"]}}`)
	page := f.changes("default")
	c := one(t, page.Changes)
	if len(c.Entries) != 1 || c.Entries[0].Text != "public plan" {
		t.Fatalf("an entry from an excluded directory must not be returned: %+v", c.Entries)
	}
}

func TestRecordedChangesOfANoteExcludedLaterAreWithdrawn(t *testing.T) {
	f := newFixture(t)
	f.write("notes/client.md", "CLIENT-PRIVATE\n\n1\n2\n3\n4\n5\n6\n7\n8\nterms v1\n")
	f.configure(`{"version":1,"sources":[{"id":"studio","kind":"markdown","root":"DIR/notes"}]}`)
	f.syncAndRead()
	f.write("notes/client.md", "CLIENT-PRIVATE\n\n1\n2\n3\n4\n5\n6\n7\n8\nterms v2\n")
	f.sync()
	f.configure(notesConfig)
	if got := f.syncAndRead(); len(got) != 0 {
		t.Fatalf("changes of a note that now matches an exclusion must not be returned: %+v", got)
	}
}

func TestHiddenChangesDoNotBlockLaterOnes(t *testing.T) {
	f := newFixture(t)
	f.emptyNotes()
	f.configure(`{"version":1,"sources":[{"id":"studio","kind":"markdown","root":"DIR/notes"}]}`)
	f.write("notes/private/plan.md", "plan\n")
	f.sync()
	f.write("notes/public.md", "hello\n")
	f.sync()
	f.configure(notesConfig)
	page, err := f.engine.Changes("default", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Changes) != 1 || page.Changes[0].Entity != "public.md" || page.More {
		t.Fatalf("a page must fill with visible changes: %+v", page)
	}
}

func TestANoteExcludedLaterIsHiddenEvenWithoutSync(t *testing.T) {
	f := newFixture(t)
	f.write("notes/client.md", "CLIENT-PRIVATE\n\n1\n2\n3\n4\n5\n6\n7\n8\nterms v1\n")
	f.configure(`{"version":1,"sources":[{"id":"studio","kind":"markdown","root":"DIR/notes"}]}`)
	f.syncAndRead()
	f.write("notes/client.md", "CLIENT-PRIVATE\n\n1\n2\n3\n4\n5\n6\n7\n8\nterms v2\n")
	f.sync()
	f.configure(notesConfig)
	if page := f.changes("default"); len(page.Changes) != 0 {
		t.Fatalf("a note that now matches an exclusion must stay hidden: %+v", page.Changes)
	}
}

func TestAFailedFirstRunIsVisibleInStatus(t *testing.T) {
	f := newFixture(t)
	f.configure(notesConfig)
	f.sync()
	status, err := f.engine.Status()
	if err != nil {
		t.Fatal(err)
	}
	if s := status.Sources[0]; s.Error != ErrUnreadable || s.LastRun == "" {
		t.Fatalf("a failed first run must be reported: %+v", s)
	}
	os.MkdirAll(f.path("notes"), 0700)
	f.write("notes/a.md", "a\n")
	if got := f.syncAndRead(); len(got) != 0 {
		t.Fatalf("the first successful run must still record quietly: %+v", got)
	}
}

func TestADeletedNoteExcludedLaterDoesNotLeakItsEarlierDiff(t *testing.T) {
	f := newFixture(t)
	f.write("notes/client.md", "CLIENT-PRIVATE\n\n1\n2\n3\n4\n5\n6\n7\n8\nterms v1\n")
	f.configure(`{"version":1,"sources":[{"id":"studio","kind":"markdown","root":"DIR/notes"}]}`)
	f.syncAndRead()
	f.write("notes/client.md", "CLIENT-PRIVATE\n\n1\n2\n3\n4\n5\n6\n7\n8\nterms v2\n")
	f.sync()
	f.configure(notesConfig)
	os.Remove(f.path("notes/client.md"))
	for _, c := range f.syncAndRead() {
		if c.Change != Deleted {
			t.Fatalf("a diff that cannot be checked against the new exclusion must be withheld: %+v", c)
		}
	}
}

func TestAPathExclusionCoversNotesFromAnEarlierRoot(t *testing.T) {
	f := newFixture(t)
	f.write("private-notes/a.md", "one\n")
	f.write("public-notes/b.md", "two\n")
	f.configure(`{"version":1,"sources":[{"id":"studio","kind":"markdown","root":"DIR/private-notes"}]}`)
	f.syncAndRead()
	f.write("private-notes/a.md", "fee=9999\n")
	f.sync()
	f.configure(`{"version":1,"sources":[{"id":"studio","kind":"markdown","root":"DIR/public-notes"}],"exclude":{"paths":["DIR/private-notes"]}}`)
	if page := f.changes("default"); len(page.Changes) != 0 {
		t.Fatalf("a change from an excluded former root must stay hidden: %+v", page.Changes)
	}
}

func TestATruncatedEntryExcludedLaterIsWithheld(t *testing.T) {
	f := newFixture(t)
	f.write("claude/s.jsonl", "")
	f.configure(`{"version":1,"sources":[{"id":"claude","kind":"claude","root":"DIR/claude"}],"max_text_bytes":8}`)
	f.syncAndRead()
	f.appendTo("claude/s.jsonl", claude("user", "/studio", "t1", `"fee=9999 CLIENT-PRIVATE"`))
	f.sync()
	f.configure(`{"version":1,"sources":[{"id":"claude","kind":"claude","root":"DIR/claude"}],"max_text_bytes":8,"exclude":{"text":["CLIENT-PRIVATE"]}}`)
	if page := f.changes("default"); len(page.Changes) != 0 {
		t.Fatalf("a cut entry cannot be checked against a new exclusion: %+v", page.Changes)
	}
}

func TestASymlinkedRootIsRead(t *testing.T) {
	f := newFixture(t)
	f.write("real/a.md", "one\n")
	if err := os.Symlink(f.path("real"), f.path("notes")); err != nil {
		t.Fatal(err)
	}
	f.configure(`{"version":1,"sources":[{"id":"studio","kind":"markdown","root":"DIR/notes"}]}`)
	f.syncAndRead()
	f.write("real/a.md", "two\n")
	if c := one(t, f.syncAndRead()); c.Entity != "a.md" || c.Change != Updated {
		t.Fatalf("unexpected change %+v", c)
	}
}

func TestReadingWithoutSyncStillExpiresOldChanges(t *testing.T) {
	f := newFixture(t)
	f.emptyNotes()
	f.engine.Ack("default", 0)
	f.write("notes/a.md", "a\n")
	f.sync()
	f.now = f.now.Add(15 * 24 * time.Hour)
	if page := f.changes("default"); !page.Missed || len(page.Changes) != 0 {
		t.Fatalf("a change past retention must expire even without a sync: %+v", page)
	}
}

func TestANoteNoLongerExcludedIsReportedWhenDeleted(t *testing.T) {
	f := newFixture(t)
	f.write("notes/client.md", "CLIENT-PRIVATE terms\n")
	f.configure(notesConfig)
	f.syncAndRead()
	f.configure(`{"version":1,"sources":[{"id":"studio","kind":"markdown","root":"DIR/notes"}]}`)
	f.syncAndRead()
	os.Remove(f.path("notes/client.md"))
	if c := one(t, f.syncAndRead()); c.Change != Deleted {
		t.Fatalf("expected the deletion, got %+v", c)
	}
}

func TestANoteUnreadableAtTheQuietStartStaysQuietWhenReadable(t *testing.T) {
	f := newFixture(t)
	f.write("notes/a.md", "existing terms\n")
	os.Chmod(f.path("notes/a.md"), 0)
	f.configure(`{"version":1,"sources":[{"id":"studio","kind":"markdown","root":"DIR/notes"}]}`)
	f.syncAndRead()
	os.Chmod(f.path("notes/a.md"), 0600)
	if got := f.syncAndRead(); len(got) != 0 {
		t.Fatalf("content that existed before the source was added is not new: %+v", got)
	}
	f.write("notes/a.md", "changed terms\n")
	if c := one(t, f.syncAndRead()); c.Change != Updated {
		t.Fatalf("a later edit is still reported: %+v", c)
	}
}

func TestASessionUnreadableAtTheQuietStartStaysQuietWhenReadable(t *testing.T) {
	f := newFixture(t)
	f.write("claude/s.jsonl", claude("user", "/studio", "t1", `"Old request."`))
	os.Chmod(f.path("claude/s.jsonl"), 0)
	f.configure(`{"version":1,"sources":[{"id":"claude","kind":"claude","root":"DIR/claude"}]}`)
	f.syncAndRead()
	os.Chmod(f.path("claude/s.jsonl"), 0600)
	if got := f.syncAndRead(); len(got) != 0 {
		t.Fatalf("entries that existed before the source was added are not new: %+v", got)
	}
	f.appendTo("claude/s.jsonl", claude("user", "/studio", "t2", `"New request."`))
	if c := one(t, f.syncAndRead()); len(c.Entries) != 1 || c.Entries[0].Text != "New request." {
		t.Fatalf("expected only the new entry, got %+v", c)
	}
}

func TestARootLinkedIntoAnExcludedPathReadsNothingFromIt(t *testing.T) {
	f := newFixture(t)
	f.write("private/a.md", "fee=9999\n")
	if err := os.Symlink(f.path("private"), f.path("notes")); err != nil {
		t.Fatal(err)
	}
	f.configure(`{"version":1,"sources":[{"id":"studio","kind":"markdown","root":"DIR/notes","backfill":true}],"exclude":{"paths":["DIR/private"]}}`)
	if got := f.syncAndRead(); len(got) != 0 {
		t.Fatalf("an excluded directory reached through a link must stay excluded: %+v", got)
	}
}

func TestADirectoryUnreadableAtTheQuietStartStaysQuietWhenReadable(t *testing.T) {
	f := newFixture(t)
	f.write("notes/old/a.md", "existing terms\n")
	f.write("claude/old/s.jsonl", claude("user", "/studio", "t1", `"Old request."`))
	os.Chmod(f.path("notes/old"), 0)
	os.Chmod(f.path("claude/old"), 0)
	f.configure(`{"version":1,"sources":[{"id":"studio","kind":"markdown","root":"DIR/notes"},{"id":"claude","kind":"claude","root":"DIR/claude"}]}`)
	f.syncAndRead()
	os.Chmod(f.path("notes/old"), 0700)
	os.Chmod(f.path("claude/old"), 0700)
	if got := f.syncAndRead(); len(got) != 0 {
		t.Fatalf("content that existed before the source was added is not new: %+v", got)
	}
	f.write("notes/old/a.md", "changed terms\n")
	if c := one(t, f.syncAndRead()); c.Change != Updated {
		t.Fatalf("a later edit is still reported: %+v", c)
	}
}

func TestASessionDirectoryReachedThroughALinkIsExcluded(t *testing.T) {
	f := newFixture(t)
	os.MkdirAll(f.path("client"), 0700)
	if err := os.Symlink(f.path("client"), f.path("alias")); err != nil {
		t.Fatal(err)
	}
	f.write("claude/s.jsonl", "")
	cfg := `{"version":1,"sources":[{"id":"claude","kind":"claude","root":"DIR/claude"}],"exclude":{"paths":["DIR/client"]}}`
	f.configure(cfg)
	f.syncAndRead()
	f.appendTo("claude/s.jsonl", claude("user", f.path("alias"), "t1", `"fee=9999"`))
	if got := f.syncAndRead(); len(got) != 0 {
		t.Fatalf("an excluded directory recorded under another name must stay excluded: %+v", got)
	}
	if rows, _ := f.engine.Store.Query("SELECT COUNT(*) FROM changes"); rows[0][0] != "0" {
		t.Fatal("an excluded entry must not be stored")
	}
}

func TestAChangeKeepsWhereItsRootPointedWhenRecorded(t *testing.T) {
	f := newFixture(t)
	f.write("private/a.md", "one\n")
	f.write("public/a.md", "one\n")
	if err := os.Symlink(f.path("private"), f.path("notes")); err != nil {
		t.Fatal(err)
	}
	f.configure(`{"version":1,"sources":[{"id":"studio","kind":"markdown","root":"DIR/notes"}]}`)
	f.syncAndRead()
	f.write("private/b.md", "fee=9999\n")
	f.sync()
	os.Remove(f.path("notes"))
	if err := os.Symlink(f.path("public"), f.path("notes")); err != nil {
		t.Fatal(err)
	}
	f.configure(`{"version":1,"sources":[{"id":"studio","kind":"markdown","root":"DIR/notes"}],"exclude":{"paths":["DIR/private"]}}`)
	if page := f.changes("default"); len(page.Changes) != 0 {
		t.Fatalf("a change read from an excluded directory must stay hidden: %+v", page.Changes)
	}
}
