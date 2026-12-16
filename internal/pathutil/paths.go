package pathutil

import (
	"encoding/json"
	"path/filepath"
)

func Canonical(path string) string {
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

func RelativePaths(text string, roots []string) []string {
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
func Paths(raw json.RawMessage) []string {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return nil
	}
	var out []string
	var visit func(any)
	visit = func(v any) {
		switch x := v.(type) {
		case string:
			if filepath.IsAbs(x) {
				out = append(out, x)
			}
		case map[string]any:
			for _, v := range x {
				visit(v)
			}
		case []any:
			for _, v := range x {
				visit(v)
			}
		}
	}
	visit(value)
	return out
}
