package app

import (
	"encoding/json"
	"strings"

	"github.com/akasha-app/akasha-senses/internal/policy"
)

func (a *App) excludedLiteral(text string) bool {
	for _, needle := range a.Config.ExcludeText {
		if needle != "" && strings.Contains(text, needle) {
			return true
		}
	}
	for _, path := range a.Config.ExcludePaths {
		if strings.Contains(text, path) || strings.Contains(text, canonicalPath(path)) {
			return true
		}
	}
	var v any
	if json.Unmarshal([]byte(text), &v) != nil {
		return false
	}
	var denied func(any) bool
	denied = func(v any) bool {
		switch x := v.(type) {
		case string:
			for _, needle := range a.Config.ExcludeText {
				if needle != "" && strings.Contains(x, needle) {
					return true
				}
			}
			for _, p := range a.Config.ExcludePaths {
				if strings.Contains(x, p) || strings.Contains(x, canonicalPath(p)) {
					return true
				}
			}
		case map[string]any:
			for _, v := range x {
				if denied(v) {
					return true
				}
			}
		case []any:
			for _, v := range x {
				if denied(v) {
					return true
				}
			}
		}
		return false
	}
	return denied(v)
}

var canonicalPath = policy.Canonical
