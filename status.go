package main

func (a *App) status(pending, delivered, held int) map[string]any {
	sources := map[string]map[string]int{}
	for _, s := range a.Config.Sources {
		sources[s.ID] = map[string]int{"observations": 0, "ununitized_observations": 0, "unassessed": 0, "failed": 0, "retry_wait": 0, "retry_exhausted": 0, "policy_hold": 0, "delivery_pending": 0, "delivery_held": 0}
	}
	for _, o := range a.State.Observations {
		if counts := sources[o.Source]; counts != nil {
			counts["observations"]++
			if !a.State.UnitObservations[o.ID] && a.eligible(o) {
				counts["ununitized_observations"]++
			}
		}
	}
	for id, limited := range a.State.CollectionLimited {
		if counts := sources[id]; counts != nil {
			if limited {
				counts["collection_limited"] = 1
			} else {
				counts["collection_limited"] = 0
			}
		}
	}
	for _, u := range a.State.Units {
		if u.Active != "" {
			continue
		}
		o, _ := a.observation(u.Observation)
		counts := sources[o.Source]
		if counts == nil {
			continue
		}
		counts["unassessed"]++
		if u.Failure != "" {
			counts["failed"]++
		}
		if u.RetryAt > a.now().Unix() {
			counts["retry_wait"]++
		}
		if u.Attempts >= a.attemptsLimit() {
			counts["retry_exhausted"]++
		}
		if !a.unitAllowed(u) || !a.remoteAllowed(u) {
			counts["policy_hold"]++
		}
	}
	for _, s := range a.State.Selections {
		if s.Receipt != nil {
			continue
		}
		o, _ := a.observation(s.Observation)
		counts := sources[o.Source]
		if counts == nil {
			continue
		}
		if s.Held != "" || !a.selectionAllowed(s) {
			counts["delivery_held"]++
		} else {
			counts["delivery_pending"]++
		}
	}
	return map[string]any{"observations": len(a.State.Observations), "assessed": len(a.State.Assessments), "pending": pending, "delivered": delivered, "held": held, "gaps": a.State.Gaps, "omissions": a.State.Omissions, "sources": sources}
}
