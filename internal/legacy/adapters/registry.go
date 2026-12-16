package adapters

import "github.com/akasha-app/akasha-senses/internal/legacy/model"

// FileAdapter decodes one source format; collection owns scans and checkpoints.
type FileAdapter interface {
	Extension() string
	Traits() Traits
	Process(*Context, model.Source, string, string, []byte)
	Complete(*Context, model.Source, map[string]bool)
}

// Traits describes common handling without making callers switch on source names.
type Traits struct {
	Document         bool
	RequiresLocation bool
}

var fileAdapters = map[string]FileAdapter{
	"claude":   claudeAdapter{},
	"codex":    codexAdapter{},
	"markdown": markdownAdapter{},
}

func Lookup(kind string) (FileAdapter, bool) { adapter, ok := fileAdapters[kind]; return adapter, ok }
func Supports(kind string) bool              { _, ok := Lookup(kind); return ok }
