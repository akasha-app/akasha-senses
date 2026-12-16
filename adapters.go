package main

import (
	"context"
	"encoding/json"
	"errors"
)

type Budget struct {
	Items int
	Bytes int
}
type Checkpoint string
type Candidate struct {
	Occurrence  string
	Observation Observation
	PolicyKnown bool
}
type Page struct {
	Candidates []Candidate
	Gaps       []Gap
	Next       Checkpoint
	More       bool
}
type Reader interface {
	Next(context.Context, Checkpoint, Budget) (Page, error)
}
type ReaderFactory func(Source) (Reader, error)

var readerFactories = map[string]ReaderFactory{}

func (a *App) commitPage(s Source, after Checkpoint, page Page) error {
	if page.More && page.Next == after {
		return errors.New("adapter made no progress")
	}
	if a.State.AdapterCheckpoint == nil {
		a.State.AdapterCheckpoint = map[string]Checkpoint{}
	}
	for _, c := range page.Candidates {
		if c.Occurrence == "" || c.Observation.Object == "" || !c.PolicyKnown {
			return errors.New("adapter identity or policy inputs unknown")
		}
		raw, _ := json.Marshal(c)
		key := s.ID + ":native:" + c.Occurrence
		if old, ok := a.State.Objects[key]; ok && old.Digest != digest(raw) {
			return errors.New("adapter occurrence conflict")
		}
	}
	for _, c := range page.Candidates {
		raw, _ := json.Marshal(c)
		key := s.ID + ":native:" + c.Occurrence
		if _, ok := a.State.Objects[key]; ok {
			continue
		}
		o := c.Observation
		o.Source = s.ID
		o.Object = s.ID + ":object:" + o.Object
		a.State.Objects[key] = ObjectState{Digest: digest(raw)}
		if a.eligible(o) {
			a.appendObservation(o)
		}
	}
	a.State.Gaps = append(a.State.Gaps, page.Gaps...)
	a.State.AdapterCheckpoint[s.ID] = page.Next
	return a.save()
}
