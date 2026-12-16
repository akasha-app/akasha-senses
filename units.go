package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

type Passage struct {
	ID          string `json:"id"`
	Observation string `json:"observation"`
	Start       int    `json:"start"`
	End         int    `json:"end"`
	Role        string `json:"role"`
	Kind        string `json:"kind"`
	Actor       string `json:"actor"`
	Text        string `json:"text"`
	Part        int    `json:"part,omitempty"`
	Parts       int    `json:"parts,omitempty"`
}
type Unit struct {
	ID             string    `json:"id"`
	Observation    string    `json:"observation"`
	Targets        []Passage `json:"targets"`
	Context        []Passage `json:"context"`
	Active         string    `json:"active,omitempty"`
	Attempts       int       `json:"attempts,omitempty"`
	RetryAt        int64     `json:"retry_at,omitempty"`
	Failure        string    `json:"failure,omitempty"`
	Fingerprint    string    `json:"fingerprint,omitempty"`
	ContextOmitted int       `json:"context_omitted"`
}
type modelPassage struct {
	ID         string `json:"id"`
	Role       string `json:"role"`
	Kind       string `json:"kind"`
	Actor      string `json:"actor"`
	Text       string `json:"text"`
	Part       int    `json:"part,omitempty"`
	Parts      int    `json:"parts,omitempty"`
	SourceTime string `json:"source_time,omitempty"`
}

func (a *App) inputLimit() int {
	if a.Config.MaxInputBytes > 0 {
		return a.Config.MaxInputBytes
	}
	return 32768
}
func (a *App) observation(id string) (Observation, bool) {
	for _, o := range a.State.Observations {
		if o.ID == id {
			return o, true
		}
	}
	return Observation{}, false
}
func parts(o Observation, start, end, limit int, kind string) []Passage {
	var out []Passage
	if start == end {
		return out
	}
	for pos := start; pos < end; {
		stop := min(pos+limit, end)
		for stop < end && !utf8.RuneStart(o.Text[stop]) {
			stop--
		}
		if stop == pos {
			break
		}
		out = append(out, Passage{ID: opaque(), Observation: o.ID, Start: pos, End: stop, Role: "target", Kind: kind, Actor: o.Actor, Text: o.Text[pos:stop]})
		pos = stop
	}
	if len(out) > 1 {
		for i := range out {
			out[i].Part = i + 1
			out[i].Parts = len(out)
		}
	}
	return out
}

type span struct {
	start, end int
	heading    string
}

func markdownSpans(text string) []span {
	var out []span
	offset := 0
	heading := ""
	for _, block := range strings.Split(text, "\n\n") {
		if strings.HasPrefix(block, "#") {
			heading = block
		}
		if strings.TrimSpace(block) != "" {
			out = append(out, span{offset, offset + len(block), heading})
		}
		offset += len(block) + 2
	}
	return out
}
func (a *App) ensureUnits() error {
	if a.State.UnitObservations == nil {
		a.State.UnitObservations = map[string]bool{}
	}
	for i, o := range a.State.Observations {
		if a.State.UnitObservations[o.ID] || !a.eligible(o) {
			continue
		}
		if o.Inherited {
			a.State.UnitObservations[o.ID] = true
			continue
		}
		var context []Passage
		source, _ := a.source(o.Source)
		chunk := min(2048, max(16, a.inputLimit()/16))
		add := func(targets []Passage, context []Passage) {
			for _, target := range targets {
				unit := Unit{ID: opaque(), Observation: o.ID, Targets: []Passage{target}, Context: append([]Passage{}, context...)}
				for len(unit.Context) > 0 {
					if _, err := a.unitRequest(unit); err == nil {
						break
					}
					unit.Context = unit.Context[1:]
					unit.ContextOmitted++
				}
				a.State.Units = append(a.State.Units, unit)
			}
		}
		if source.Kind == "markdown" {
			var previous *Observation
			for j := i - 1; j >= 0; j-- {
				if a.State.Observations[j].Object == o.Object {
					p := a.State.Observations[j]
					previous = &p
					break
				}
			}
			old := map[string]int{}
			fresh := map[string]int{}
			newSpans := markdownSpans(o.Text)
			var oldSpans []span
			if previous != nil {
				oldSpans = markdownSpans(previous.Text)
			}
			nearby := func(document Observation, spans []span, index int) []Passage {
				var result []Passage
				for _, j := range []int{index - 1, index + 1} {
					if j >= 0 && j < len(spans) {
						s := spans[j]
						for _, p := range parts(document, s.start, s.end, chunk, document.Kind) {
							p.Role = "context"
							result = append(result, p)
						}
					}
				}
				return result
			}
			if previous != nil && previous.Kind != "removed" {
				for _, s := range markdownSpans(previous.Text) {
					old[previous.Text[s.start:s.end]]++
				}
			}
			for index, s := range newSpans {
				text := o.Text[s.start:s.end]
				fresh[text]++
				if old[text] > 0 {
					old[text]--
					continue
				}
				ctx := nearby(o, newSpans, index)
				if s.heading != "" && s.heading != text {
					start := strings.LastIndex(o.Text[:s.start], s.heading)
					ctx = append(ctx, Passage{ID: opaque(), Observation: o.ID, Start: start, End: start + len(s.heading), Role: "context", Kind: "heading", Actor: o.Actor, Text: s.heading})
				}
				if previous != nil && index < len(oldSpans) && a.eligible(*previous) {
					oldSpan := oldSpans[index]
					for _, p := range parts(*previous, oldSpan.start, oldSpan.end, chunk, "prior_text") {
						p.Role = "context"
						ctx = append(ctx, p)
					}
				}
				add(parts(o, s.start, s.end, chunk, "document"), ctx)
			}
			if previous != nil && a.eligible(*previous) {
				for index, s := range oldSpans {
					text := previous.Text[s.start:s.end]
					if fresh[text] > 0 {
						fresh[text]--
						continue
					}
					ctx := nearby(*previous, oldSpans, index)
					if index < len(newSpans) {
						current := newSpans[index]
						for _, p := range parts(o, current.start, current.end, chunk, o.Kind) {
							p.Role = "context"
							ctx = append(ctx, p)
						}
					}
					add(parts(*previous, s.start, s.end, chunk, "prior_text"), ctx)
				}
			}
		} else {
			begin := max(0, i-4)
			for j := begin; j < i; j++ {
				p := a.State.Observations[j]
				if p.Object != o.Object || !a.eligible(p) {
					continue
				}
				for _, v := range parts(p, 0, len(p.Text), chunk, p.Kind) {
					v.Role = "context"
					context = append(context, v)
				}
			}
			if o.Kind == "tool_result" && o.CallID != "" {
				for j := i - 1; j >= 0; j-- {
					p := a.State.Observations[j]
					if p.Object == o.Object && p.Kind == "tool_call" && p.CallID == o.CallID {
						found := false
						for _, c := range context {
							if c.Observation == p.ID {
								found = true
							}
						}
						if !found && a.eligible(p) {
							for _, v := range parts(p, 0, len(p.Text), chunk, p.Kind) {
								v.Role = "context"
								context = append(context, v)
							}
						}
						break
					}
				}
			}
			add(parts(o, 0, len(o.Text), chunk, o.Kind), context)
		}
		a.State.UnitObservations[o.ID] = true
	}
	return a.save()
}
func (a *App) unitRequest(u Unit) ([]byte, error) {
	var passages []modelPassage
	for _, p := range append(append([]Passage{}, u.Context...), u.Targets...) {
		o, ok := a.observation(p.Observation)
		if !ok || p.Start < 0 || p.End > len(o.Text) || p.End < p.Start || o.Text[p.Start:p.End] != p.Text {
			return nil, errors.New("invalid immutable passage span")
		}
		passages = append(passages, modelPassage{ID: p.ID, Role: p.Role, Kind: p.Kind, Actor: p.Actor, Text: p.Text, Part: p.Part, Parts: p.Parts, SourceTime: o.SourceTime})
	}
	b, err := json.Marshal(map[string]any{"version": 1, "criteria": a.Config.Criteria, "passages": passages})
	if err != nil {
		return nil, err
	}
	if len(b) > a.inputLimit() {
		return nil, errors.New("request metadata or required context exceeds input budget")
	}
	return b, nil
}
func (a *App) unitAllowed(u Unit) bool {
	o, ok := a.observation(u.Observation)
	if !ok || !a.eligible(o) {
		return false
	}
	for _, p := range append(append([]Passage{}, u.Context...), u.Targets...) {
		o, ok := a.observation(p.Observation)
		if !ok || !a.eligible(o) {
			return false
		}
	}
	return true
}

func (a *App) remoteAllowed(u Unit) bool {
	if a.Config.Mode == "local" {
		return true
	}
	if a.Config.Mode != "remote" {
		return false
	}
	for _, p := range append(append([]Passage{}, u.Context...), u.Targets...) {
		o, ok := a.observation(p.Observation)
		if !ok {
			return false
		}
		s, ok := a.source(o.Source)
		if !ok {
			return false
		}
		category := p.Kind
		if category == "heading" || category == "prior_text" {
			category = "document"
		}
		allowed := false
		for _, c := range s.RemoteCategories {
			if c == category {
				allowed = true
			}
		}
		if !allowed {
			return false
		}
	}
	return true
}
func validateUnitResponse(b []byte, u Unit) ([]ModelSelection, error) {
	var r ModelResponse
	if err := strictJSON(b, &r); err != nil {
		return nil, err
	}
	if r.Version != 1 || r.Selections == nil || len(*r.Selections) > 16 {
		return nil, errors.New("invalid model response")
	}
	allowed := map[string]bool{}
	targets := map[string]bool{}
	for _, p := range u.Context {
		allowed[p.ID] = true
	}
	for _, p := range u.Targets {
		allowed[p.ID] = true
		targets[p.ID] = true
	}
	for _, s := range *r.Selections {
		if strings.TrimSpace(s.Summary) == "" || len(s.Summary) > 8192 || len(s.Citations) == 0 {
			return nil, errors.New("invalid selection")
		}
		seen := map[string]bool{}
		target := false
		for _, id := range s.Citations {
			if !allowed[id] || seen[id] {
				return nil, errors.New("invalid citation")
			}
			seen[id] = true
			target = target || targets[id]
		}
		if !target {
			return nil, errors.New("no target citation")
		}
	}
	return *r.Selections, nil
}
func (a *App) selectionAllowed(s Selection) bool {
	o, ok := a.observation(s.Observation)
	if !ok || !a.eligible(o) {
		return false
	}
	if s.Assessment == "" {
		return true
	}
	assessment, ok := a.State.Assessments[s.Assessment]
	if !ok {
		return false
	}
	for _, p := range assessment.Inputs {
		o, ok := a.observation(p.Observation)
		if !ok || !a.eligible(o) {
			return false
		}
	}
	return true
}
func (a *App) Screen() error   { return a.screenUnits(false) }
func (a *App) Rescreen() error { return a.screenUnits(true) }
func (a *App) screenUnits(rescreen bool) error {
	if err := a.refreshPolicy(); err != nil {
		return err
	}
	if err := a.ensureUnits(); err != nil {
		return err
	}
	count, inputBytes := 0, 0
	var failures []error
	for _, i := range a.screeningOrder() {
		u := &a.State.Units[i]
		if err := a.refreshPolicy(); err != nil {
			return err
		}
		o, _ := a.observation(u.Observation)
		src, _ := a.source(o.Source)
		if !src.Screen || !a.unitAllowed(*u) || !rescreen && u.Active != "" {
			continue
		}
		blockedEarlier := false
		if !rescreen {
			for j := 0; j < i; j++ {
				prior := a.State.Units[j]
				priorObservation, _ := a.observation(prior.Observation)
				if priorObservation.Object == o.Object && prior.Active == "" && a.unitAllowed(prior) {
					blockedEarlier = true
					break
				}
			}
		}
		if blockedEarlier {
			continue
		}
		if count >= a.Config.MaxItems {
			break
		}
		fingerprintBytes, _ := json.Marshal([]any{a.Config.Screener, a.Config.Criteria, a.Config.Mode, a.Config.ModelIdentity})
		fingerprint := digest(fingerprintBytes)
		if u.Fingerprint != fingerprint {
			u.Fingerprint = fingerprint
			u.Attempts = 0
			u.RetryAt = 0
			u.Failure = ""
		}
		if !rescreen && (u.Attempts >= a.attemptsLimit() || u.RetryAt > a.now().Unix()) {
			failures = append(failures, fmt.Errorf("screen %s: retry_hold", u.ID))
			continue
		}
		if !a.remoteAllowed(*u) {
			failures = append(failures, fmt.Errorf("screen %s: policy_hold", u.ID))
			continue
		}
		request, err := a.unitRequest(*u)
		if err != nil {
			failures = append(failures, fmt.Errorf("screen %s: input_budget", u.ID))
			continue
		}
		runLimit := a.Config.MaxRunInputBytes
		if runLimit == 0 {
			runLimit = 4 << 20
		}
		if inputBytes+len(request) > runLimit {
			break
		}
		count++
		inputBytes += len(request)
		u.Attempts++
		if err := a.save(); err != nil {
			return err
		}
		result, err := a.command(a.Config.Screener, request)
		if err != nil {
			u.Failure = "command_failed"
			u.RetryAt = a.now().Unix() + int64(min(60, 1<<min(u.Attempts, 6)))
			if saveErr := a.save(); saveErr != nil {
				return saveErr
			}
			failures = append(failures, fmt.Errorf("screen %s: command_failed", u.ID))
			continue
		}
		selections, err := validateUnitResponse(result, *u)
		if err != nil {
			u.Failure = "invalid_response"
			u.RetryAt = a.now().Unix() + int64(min(60, 1<<min(u.Attempts, 6)))
			if saveErr := a.save(); saveErr != nil {
				return saveErr
			}
			failures = append(failures, fmt.Errorf("screen %s: invalid_response", u.ID))
			continue
		}
		if err = a.refreshPolicy(); err != nil {
			return err
		}
		src, _ = a.source(o.Source)
		if !src.Screen || !a.unitAllowed(*u) || !a.remoteAllowed(*u) {
			continue
		}
		id := opaque()
		u.Failure = ""
		u.RetryAt = 0
		command, _ := json.Marshal(a.Config.Screener)
		a.State.Assessments[id] = Assessment{ID: id, Unit: u.ID, Observation: u.Observation, Request: request, Response: result, Inputs: append(append([]Passage{}, u.Context...), u.Targets...), CriteriaDigest: digest([]byte(a.Config.Criteria)), CommandDigest: digest(command), ModelIdentity: a.Config.ModelIdentity, Mode: a.Config.Mode, AdapterVersion: "native-v1"}
		attempted := false
		for _, s := range a.State.Selections {
			if s.Unit == u.ID && s.Batch != nil {
				attempted = true
			}
		}
		if !attempted {
			kept := a.State.Selections[:0]
			for _, s := range a.State.Selections {
				if s.Unit != u.ID {
					kept = append(kept, s)
				}
			}
			a.State.Selections = kept
			for _, s := range selections {
				a.State.Selections = append(a.State.Selections, Selection{ID: opaque(), Observation: u.Observation, Summary: s.Summary, Citations: s.Citations, Unit: u.ID, Assessment: id})
			}
			u.Active = id
		}
		if err = a.save(); err != nil {
			return err
		}
	}
	return errors.Join(failures...)
}
