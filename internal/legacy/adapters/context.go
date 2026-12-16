package adapters

import "github.com/akasha-app/akasha-senses/internal/legacy/model"

// Context exposes the existing prototype's admission hooks, not storage ownership.
// Revision 2 will replace observation decoding with the raw-data boundary.
type Context struct {
	Config     *model.Config
	State      *model.State
	Allowed    func(model.Observation) bool
	DeniedPath func(string) bool
	Append     func(model.Observation)
	ReportGap  func(string, string)
}

type Source = model.Source
type Observation = model.Observation
type ObjectState = model.ObjectState

func (a *Context) eligible(o Observation) bool     { return a.Allowed(o) }
func (a *Context) pathDenied(path string) bool     { return a.DeniedPath(path) }
func (a *Context) appendObservation(o Observation) { a.Append(o) }
func (a *Context) gap(source, reason string)       { a.ReportGap(source, reason) }
