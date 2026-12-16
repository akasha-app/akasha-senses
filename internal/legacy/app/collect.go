package app

import "github.com/akasha-app/akasha-senses/internal/legacy/collection"

var readerFactories = map[string]ReaderFactory{}

func (a *App) collector() *collection.Collector {
	return &collection.Collector{Config: &a.Config, State: &a.State, Readers: readerFactories,
		RefreshPolicy: a.refreshPolicy, Allowed: a.eligible, DeniedPath: a.pathDenied,
		Append: a.appendObservation, Save: a.save}
}
func (a *App) Collect() error { return a.collector().Collect() }
func (a *App) commitPage(s Source, after Checkpoint, page Page) error {
	return a.collector().CommitPage(s, after, page)
}
