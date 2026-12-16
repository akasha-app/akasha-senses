package main

// Alternate backlog and newly observed objects while keeping each object's order.
func (a *App) screeningOrder() []int {
	var sourceOrder []string
	for _, s := range a.Config.Sources {
		sourceOrder = append(sourceOrder, s.ID)
	}
	queues := map[string][]int{}
	for _, source := range sourceOrder {
		objects := map[string][]int{}
		var names []string
		for i, u := range a.State.Units {
			o, _ := a.observation(u.Observation)
			if o.Source != source {
				continue
			}
			if _, ok := objects[o.Object]; !ok {
				names = append(names, o.Object)
			}
			objects[o.Object] = append(objects[o.Object], i)
		}
		if a.State.ScreenFresh {
			for i, j := 0, len(names)-1; i < j; i, j = i+1, j-1 {
				names[i], names[j] = names[j], names[i]
			}
		}
		for _, name := range names {
			queues[source] = append(queues[source], objects[name]...)
		}
	}
	var order []int
	for position := 0; ; position++ {
		added := false
		for offset := 0; offset < len(sourceOrder); offset++ {
			source := sourceOrder[(a.State.ScreenOffset+offset)%len(sourceOrder)]
			if position < len(queues[source]) {
				order = append(order, queues[source][position])
				added = true
			}
		}
		if !added {
			break
		}
	}
	a.State.ScreenFresh = !a.State.ScreenFresh
	if len(sourceOrder) > 0 {
		a.State.ScreenOffset = (a.State.ScreenOffset + 1) % len(sourceOrder)
	}
	return order
}
