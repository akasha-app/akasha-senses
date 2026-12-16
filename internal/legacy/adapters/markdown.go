package adapters

import "strings"

type markdownAdapter struct{}

func (markdownAdapter) Extension() string { return ".md" }
func (markdownAdapter) Traits() Traits    { return Traits{Document: true} }
func (markdownAdapter) Process(a *Context, s Source, object, path string, b []byte) {
	a.markdown(s, object, path, b)
}
func (markdownAdapter) Complete(a *Context, s Source, visited map[string]bool) {

	for object, state := range a.State.Objects {
		if strings.HasPrefix(object, s.ID+":") && !visited[object] && state.Digest != "removed" {
			path := state.Path
			if path == "" {
				continue
			}
			if a.pathDenied(path) {
				continue
			}
			state.Revision++
			state.Digest = "removed"
			a.State.Objects[object] = state
			a.appendObservation(Observation{Source: s.ID, Object: object, Revision: state.Revision, Kind: "removed", Actor: "unknown", Paths: []string{path}})
		}
	}
}

func (a *Context) markdown(s Source, object, path string, b []byte) {
	state := a.State.Objects[object]
	hash := digest(b)
	if state.Digest == hash {
		return
	}
	state.Revision++
	state.Digest = hash
	o := Observation{Source: s.ID, Object: object, Revision: state.Revision, Kind: "document", Actor: "unknown", Text: string(b), Paths: []string{path}}
	if !a.eligible(o) {
		state.Denied = true
		a.State.Objects[object] = state
		return
	}
	a.State.Objects[object] = state
	state.Path = path
	a.State.Objects[object] = state
	a.appendObservation(o)
}
