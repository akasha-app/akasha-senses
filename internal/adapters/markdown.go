package adapters

import (
	"github.com/akasha-app/akasha-senses/internal/identity"
	"github.com/akasha-app/akasha-senses/internal/model"
)

type markdown struct{}

func (markdown) Format() string   { return "markdown" }
func (markdown) IsDocument() bool { return true }

func (markdown) Extension() string { return ".md" }
func (markdown) Read(source, object, path string, after Checkpoint, limit int) (Page, error) {
	data, err := stableRead(path)
	if err != nil {
		return Page{}, err
	}
	page := Page{Checkpoint: after, Bytes: len(data)}
	hash := identity.Hash(data)
	if after.Prefix == hash && !after.Removed {
		return page, nil
	}
	page.Checkpoint = Checkpoint{Generation: after.Generation + 1, Offset: int64(len(data)), Prefix: hash}
	raw := model.Raw{Source: source, Object: object, Generation: page.Checkpoint.Generation, Data: data, Format: "markdown", Document: true, End: int64(len(data))}
	raw.ID = identity.Of([]any{source, object, raw.Generation})
	page.Records = []model.Raw{raw}
	return page, nil
}
