package config

import (
	"strings"
	"testing"
)

func TestParseFillsDefaults(t *testing.T) {
	c, err := Parse([]byte(`{"version":1,"sources":[
		{"id":"claude","kind":"claude","root":"/logs/"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if c.RetentionDays != 14 || c.MaxTextBytes != 65536 {
		t.Fatalf("defaults not applied: %+v", c)
	}
	if got := c.Sources[0]; got.Root != "/logs" || len(got.Entries) != 1 || got.Entries[0] != EntryMessage {
		t.Fatalf("session defaults not applied: %+v", got)
	}
}

func TestParseRejectsInvalidConfigurations(t *testing.T) {
	cases := map[string]string{
		"unknown key":          `{"version":1,"sources":[{"id":"a","kind":"markdown","root":"/a"}],"extra":1}`,
		"wrong version":        `{"version":2,"sources":[{"id":"a","kind":"markdown","root":"/a"}]}`,
		"no sources":           `{"version":1,"sources":[]}`,
		"relative root":        `{"version":1,"sources":[{"id":"a","kind":"markdown","root":"a"}]}`,
		"bad id":               `{"version":1,"sources":[{"id":"A","kind":"markdown","root":"/a"}]}`,
		"duplicate id":         `{"version":1,"sources":[{"id":"a","kind":"markdown","root":"/a"},{"id":"a","kind":"markdown","root":"/b"}]}`,
		"unknown kind":         `{"version":1,"sources":[{"id":"a","kind":"slack","root":"/a"}]}`,
		"command kind":         `{"version":1,"sources":[{"id":"a","kind":"command"}]}`,
		"unknown entry":        `{"version":1,"sources":[{"id":"a","kind":"codex","root":"/a","entries":["thinking"]}]}`,
		"entries on notes":     `{"version":1,"sources":[{"id":"a","kind":"markdown","root":"/a","entries":["message"]}]}`,
		"unknown source key":   `{"version":1,"sources":[{"id":"a","kind":"markdown","root":"/a","window":true}]}`,
		"relative exclusion":   `{"version":1,"sources":[{"id":"a","kind":"markdown","root":"/a"}],"exclude":{"paths":["x"]}}`,
		"empty exclusion text": `{"version":1,"sources":[{"id":"a","kind":"markdown","root":"/a"}],"exclude":{"text":[""]}}`,
		"zero retention":       `{"version":1,"sources":[{"id":"a","kind":"markdown","root":"/a"}],"retention_days":0}`,
		"zero text limit":      `{"version":1,"sources":[{"id":"a","kind":"markdown","root":"/a"}],"max_text_bytes":0}`,
		"stray closing brace":  `{"version":1,"sources":[{"id":"a","kind":"markdown","root":"/a"}]}}`,
	}
	for name, input := range cases {
		if _, err := Parse([]byte(input)); err == nil || !strings.HasPrefix(err.Error(), "invalid configuration") {
			t.Errorf("%s: expected an invalid configuration error, got %v", name, err)
		}
	}
}

func TestPathExclusionCoversDescendantsOnly(t *testing.T) {
	e := Exclude{Paths: []string{"/notes/private"}}
	if !e.ExcludesPath("/notes/private") || !e.ExcludesPath("/notes/private/a.md") {
		t.Fatal("excluded directory and its descendants must be excluded")
	}
	if e.ExcludesPath("/notes/private-plans/a.md") || e.ExcludesPath("/notes/a.md") {
		t.Fatal("siblings sharing a prefix must not be excluded")
	}
}

func TestScopeChangesWithWhatTheSourceReads(t *testing.T) {
	a := Source{Kind: KindMarkdown, Root: "/a", Backfill: true}
	b := Source{Kind: KindMarkdown, Root: "/a"}
	c := Source{Kind: KindMarkdown, Root: "/b"}
	if a.Scope() != b.Scope() || a.Scope() == c.Scope() {
		t.Fatal("scope must depend on what is read, not on reporting options")
	}
}

func TestPathExclusionIgnoresATrailingSeparator(t *testing.T) {
	c, err := Parse([]byte(`{"version":1,"sources":[{"id":"notes","kind":"markdown","root":"/studio"}],"exclude":{"paths":["/studio/private/"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if !c.Exclude.ExcludesPath("/studio/private") || !c.Exclude.ExcludesPath("/studio/private/a.md") {
		t.Fatal("a directory written with a trailing separator must still be excluded")
	}
}
