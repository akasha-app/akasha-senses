package adapters

import (
	"context"

	"github.com/akasha-app/akasha-senses/internal/legacy/model"
)

type Budget struct {
	Items int
	Bytes int
}
type Checkpoint = model.Checkpoint
type Candidate struct {
	Occurrence  string
	Observation model.Observation
	PolicyKnown bool
}
type Page struct {
	Candidates []Candidate
	Gaps       []model.Gap
	Next       Checkpoint
	More       bool
}
type Reader interface {
	Next(context.Context, Checkpoint, Budget) (Page, error)
}
type ReaderFactory func(model.Source) (Reader, error)
