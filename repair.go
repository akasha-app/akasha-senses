package main

import "errors"

func (a *App) RetrySelection(id string) error {
	for i := range a.State.Selections {
		s := &a.State.Selections[i]
		if s.ID != id {
			continue
		}
		if !a.selectionAllowed(*s) {
			return errors.New("selection unavailable")
		}
		if s.Receipt != nil {
			return errors.New("selection already delivered")
		}
		s.Attempts = 0
		s.RetryAt = 0
		s.Held = ""
		return a.save()
	}
	return errors.New("selection unavailable")
}
