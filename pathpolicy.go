package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
)

func canonicalPath(path string) string {
	path = filepath.Clean(path)
	current := path
	var suffix []string
	for {
		resolved, err := filepath.EvalSymlinks(current)
		if err == nil {
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, suffix[i])
			}
			return resolved
		}
		parent := filepath.Dir(current)
		if parent == current {
			return path
		}
		suffix = append(suffix, filepath.Base(current))
		current = parent
	}
}

func relativePolicyPaths(text string, roots []string) []string {
	var v any
	if json.Unmarshal([]byte(text), &v) != nil {
		return nil
	}
	var out []string
	var visit func(any, string)
	visit = func(v any, key string) {
		switch x := v.(type) {
		case string:
			if key == "path" || key == "file_path" || key == "directory" || key == "cwd" || key == "workdir" {
				if filepath.IsAbs(x) {
					out = append(out, filepath.Clean(x))
				} else {
					for _, root := range roots {
						out = append(out, filepath.Join(root, x))
					}
				}
			}
		case map[string]any:
			for k, v := range x {
				visit(v, k)
			}
		case []any:
			for _, v := range x {
				visit(v, key)
			}
		}
	}
	visit(v, "")
	return out
}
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
