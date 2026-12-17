package policy

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/akasha-app/akasha-senses/internal/config"
	"github.com/akasha-app/akasha-senses/internal/model"
	"github.com/akasha-app/akasha-senses/internal/storage"
)

func PathDenied(c config.Config, path string) bool {
	path = Canonical(path)
	for _, root := range c.Policy.ExcludePaths {
		rel, err := filepath.Rel(Canonical(root), path)
		if err == nil && (rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
			return true
		}
	}
	return false
}
func TextDenied(c config.Config, text string) bool {
	for _, needle := range append(append([]string{}, c.Policy.ExcludeText...), c.Policy.ExcludePaths...) {
		if needle != "" && strings.Contains(text, needle) {
			return true
		}
	}
	var value any
	if json.Unmarshal([]byte(text), &value) != nil {
		return false
	}
	var check func(any) bool
	check = func(v any) bool {
		switch x := v.(type) {
		case string:
			for _, needle := range append(append([]string{}, c.Policy.ExcludeText...), c.Policy.ExcludePaths...) {
				if needle != "" && strings.Contains(x, needle) {
					return true
				}
			}
		case map[string]any:
			for _, child := range x {
				if check(child) {
					return true
				}
			}
		case []any:
			for _, child := range x {
				if check(child) {
					return true
				}
			}
		}
		return false
	}
	return check(value)
}
func ToolDenied(c config.Config, tool string) bool {
	for _, name := range c.Policy.ExcludeTools {
		if name == tool {
			return true
		}
	}
	return false
}
func Eligible(s *storage.Store, c config.Config, raw model.Raw) bool {
	source, ok := c.Source(raw.Source)
	if !ok {
		return false
	}
	if PathDenied(c, source.Root) || TextDenied(c, string(raw.Data)) || TextDenied(c, raw.Guard) {
		return false
	}
	// Older compound results retained only their last call's guard.
	if raw.Guard != "" && len(raw.Tools) > 1 && len(raw.Guards) == 0 {
		return false
	}
	for _, guard := range raw.Guards {
		if TextDenied(c, guard) {
			return false
		}
	}
	for _, tool := range raw.Tools {
		if ToolDenied(c, tool) {
			return false
		}
	}
	if !raw.Document && len(c.Policy.ExcludePaths) > 0 && !raw.LocationKnown {
		return false
	}
	for _, path := range raw.Paths {
		if PathDenied(c, path) {
			return false
		}
	}
	rows, err := s.Query("SELECT denied FROM objects WHERE source=? AND path=?", raw.Source, raw.Object)
	return err == nil && (len(rows) == 0 || rows[0][0] == "0")
}
func ReadRaw(s *storage.Store, c config.Config, id string) (model.Raw, bool) {
	raw, _, ok := ReadRawBody(s, c, id)
	return raw, ok
}
func ReadRawBody(s *storage.Store, c config.Config, id string) (model.Raw, string, bool) {
	rows, err := s.Query("SELECT body FROM raw WHERE id=?", id)
	if err != nil || len(rows) == 0 {
		return model.Raw{}, "", false
	}
	var raw model.Raw
	if json.Unmarshal([]byte(rows[0][0]), &raw) != nil || !Eligible(s, c, raw) {
		return raw, "", false
	}
	return raw, rows[0][0], true
}
func ReadBlock(s *storage.Store, c config.Config, id string) (model.Block, bool) {
	rows, err := s.Query("SELECT body FROM blocks WHERE id=?", id)
	if err != nil || len(rows) == 0 {
		return model.Block{}, false
	}
	var b model.Block
	if json.Unmarshal([]byte(rows[0][0]), &b) != nil {
		return b, false
	}
	_, ok := ReadRaw(s, c, b.RawID)
	return b, ok
}
func Category(kind string) string {
	if kind == "document" || kind == "removed" || kind == "prior_text" {
		return "document"
	}
	return kind
}
func RemoteAllowed(c config.Config, sourceID, kind string) bool {
	if c.LLM.Mode != "remote" {
		return true
	}
	source, ok := c.Source(sourceID)
	if !ok {
		return false
	}
	for _, category := range source.RemoteCategories {
		if category == Category(kind) {
			return true
		}
	}
	return false
}
