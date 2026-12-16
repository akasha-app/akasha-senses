package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
)

type readCursor struct {
	Store string `json:"store"`
	After int    `json:"after"`
	Upper int    `json:"upper"`
}
type ReadPage struct {
	Observations []Observation `json:"observations"`
	Next         string        `json:"next"`
	Complete     bool          `json:"complete"`
}

func (a *App) cursor(c readCursor) string {
	b, _ := json.Marshal(c)
	mac := hmac.New(sha256.New, []byte(a.State.CursorKey))
	mac.Write(b)
	return base64.RawURLEncoding.EncodeToString(b) + "." + hex.EncodeToString(mac.Sum(nil))
}
func (a *App) ReadPage(after string, limit int) (ReadPage, error) {
	if limit < 1 || limit > 1000 {
		return ReadPage{}, errors.New("invalid read limit")
	}
	c := readCursor{Store: a.State.StoreID, Upper: len(a.State.Observations)}
	if after != "" {
		pair := strings.Split(after, ".")
		if len(pair) != 2 {
			return ReadPage{}, errors.New("invalid cursor")
		}
		b, err := base64.RawURLEncoding.DecodeString(pair[0])
		if err != nil {
			return ReadPage{}, errors.New("invalid cursor")
		}
		sig, err := hex.DecodeString(pair[1])
		if err != nil {
			return ReadPage{}, errors.New("invalid cursor")
		}
		mac := hmac.New(sha256.New, []byte(a.State.CursorKey))
		mac.Write(b)
		if !hmac.Equal(sig, mac.Sum(nil)) || strictJSON(b, &c) != nil || c.Store != a.State.StoreID || c.After < 0 || c.Upper < 0 || c.Upper > len(a.State.Observations) || c.Upper != 0 && c.After > c.Upper {
			return ReadPage{}, errors.New("foreign or invalid cursor")
		}
		if c.Upper == 0 {
			c.Upper = len(a.State.Observations)
		}
	}
	page := ReadPage{Observations: []Observation{}}
	for c.After < c.Upper && len(page.Observations) < limit {
		o := a.State.Observations[c.After]
		c.After++
		if a.eligible(o) {
			page.Observations = append(page.Observations, o)
		}
	}
	page.Complete = c.After == c.Upper
	if page.Complete {
		c.Upper = 0
	}
	page.Next = a.cursor(c)
	return page, nil
}

type Evidence struct {
	Selection    Selection     `json:"selection"`
	Assessment   Assessment    `json:"assessment"`
	Passages     []Passage     `json:"passages"`
	Observations []Observation `json:"observations"`
}

func (a *App) Resolve(source string) (*Evidence, error) {
	for _, s := range a.State.Selections {
		if "senses:"+s.ID == source {
			if !a.selectionAllowed(s) {
				return nil, errors.New("evidence unavailable")
			}
			record, ok := a.State.Assessments[s.Assessment]
			if !ok {
				return nil, errors.New("evidence unavailable")
			}
			evidence := &Evidence{Selection: s, Assessment: record, Observations: a.Read(source)}
			for _, id := range s.Citations {
				for _, p := range record.Inputs {
					if p.ID == id {
						evidence.Passages = append(evidence.Passages, p)
					}
				}
			}
			if len(evidence.Passages) != len(s.Citations) {
				return nil, errors.New("evidence unavailable")
			}
			return evidence, nil
		}
	}
	return nil, errors.New("evidence unavailable")
}
