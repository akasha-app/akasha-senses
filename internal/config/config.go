package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	KindClaude   = "claude"
	KindCodex    = "codex"
	KindMarkdown = "markdown"

	EntryMessage    = "message"
	EntryToolCall   = "tool_call"
	EntryToolResult = "tool_result"
)

type Config struct {
	Version       int      `json:"version"`
	Sources       []Source `json:"sources"`
	Exclude       Exclude  `json:"exclude"`
	RetentionDays int      `json:"retention_days"`
	MaxTextBytes  int      `json:"max_text_bytes"`
}

type Exclude struct {
	Paths []string `json:"paths"`
	Text  []string `json:"text"`
	Tools []string `json:"tools"`
}

type Source struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Root     string   `json:"root"`
	Entries  []string `json:"entries"`
	Backfill bool     `json:"backfill"`
}

// Scope identifies what a source reads; a different scope starts the source over.
func (s Source) Scope() string {
	data, _ := json.Marshal([]any{s.Kind, s.Root})
	return string(data)
}

func (s Source) Reports(entryType string) bool {
	for _, e := range s.Entries {
		if e == entryType {
			return true
		}
	}
	return false
}

func (e Exclude) ExcludesPath(path string) bool {
	for _, p := range e.Paths {
		if path == p || strings.HasPrefix(path, strings.TrimSuffix(p, string(filepath.Separator))+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func (e Exclude) ExcludesText(text string) bool {
	for _, t := range e.Text {
		if strings.Contains(text, t) {
			return true
		}
	}
	return false
}

func (e Exclude) ExcludesTool(name string) bool {
	for _, t := range e.Tools {
		if t == name {
			return true
		}
	}
	return false
}

var sourceID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

func Parse(data []byte) (*Config, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	c := Config{RetentionDays: 14, MaxTextBytes: 65536}
	if err := decoder.Decode(&c); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, errors.New("invalid configuration: trailing data")
	}
	if c.Version != 1 {
		return nil, errors.New("invalid configuration: version must be 1")
	}
	if len(c.Sources) == 0 {
		return nil, errors.New("invalid configuration: no sources")
	}
	if c.RetentionDays <= 0 || c.MaxTextBytes <= 0 {
		return nil, errors.New("invalid configuration: limits must be positive")
	}
	for i, p := range c.Exclude.Paths {
		if !filepath.IsAbs(p) {
			return nil, fmt.Errorf("invalid configuration: exclude path %q is not absolute", p)
		}
		c.Exclude.Paths[i] = filepath.Clean(p)
	}
	for _, t := range c.Exclude.Text {
		if t == "" {
			return nil, errors.New("invalid configuration: empty exclude text")
		}
	}
	seen := map[string]bool{}
	for i := range c.Sources {
		s := &c.Sources[i]
		if err := normalizeSource(s); err != nil {
			return nil, fmt.Errorf("invalid configuration: source %q: %w", s.ID, err)
		}
		if seen[s.ID] {
			return nil, fmt.Errorf("invalid configuration: duplicate source %q", s.ID)
		}
		seen[s.ID] = true
	}
	return &c, nil
}

func normalizeSource(s *Source) error {
	if !sourceID.MatchString(s.ID) {
		return errors.New("id must use lowercase letters, digits and -")
	}
	switch s.Kind {
	case KindClaude, KindCodex, KindMarkdown:
		if !filepath.IsAbs(s.Root) {
			return errors.New("root must be an absolute path")
		}
		s.Root = filepath.Clean(s.Root)
	default:
		return fmt.Errorf("unknown kind %q", s.Kind)
	}
	if s.Kind == KindClaude || s.Kind == KindCodex {
		if s.Entries == nil {
			s.Entries = []string{EntryMessage}
		}
		for _, e := range s.Entries {
			if e != EntryMessage && e != EntryToolCall && e != EntryToolResult {
				return fmt.Errorf("unknown entry type %q", e)
			}
		}
	} else if s.Entries != nil {
		return errors.New("entries apply only to session sources")
	}
	return nil
}
