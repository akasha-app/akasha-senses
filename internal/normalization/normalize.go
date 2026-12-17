package normalization

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/akasha-app/akasha-senses/internal/config"
	"github.com/akasha-app/akasha-senses/internal/formats"
	"github.com/akasha-app/akasha-senses/internal/identity"
	"github.com/akasha-app/akasha-senses/internal/model"
	"github.com/akasha-app/akasha-senses/internal/policy"
	"github.com/akasha-app/akasha-senses/internal/storage"
)

const Version = "context-v2.2"

type group struct {
	source, object string
	generation     int
	boundary       int64
	blocks         []model.Block
	previous       []model.Block
	complete       bool
	document       bool
}

func Normalize(ctx context.Context, s *storage.Store, c config.Config) error {
	sources, args := storage.List(c.SourceIDs(func(source config.Source) bool { return source.Normalize }))
	rows, err := s.Query("SELECT id FROM raw WHERE normalized=0 AND source IN "+sources+" ORDER BY seq LIMIT ?", append(args, c.Runner.NormalizeRecords)...)
	if err != nil {
		return err
	}
	groups := map[string]*group{}
	var order []*group
	var processed, held []string
	var decodedBytes int
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		raw, ok := policy.ReadRaw(s, c, row[0])
		if !ok {
			held = append(held, row[0])
			continue
		}
		source, ok := c.Source(raw.Source)
		if !ok || !source.Normalize {
			continue
		}
		if decodedBytes+len(raw.Data) > c.Runner.CollectBytes {
			break
		}
		decodedBytes += len(raw.Data)
		record, err := formats.Decode(raw.Format, raw.Data)
		if raw.Removed {
			record = formats.Record{Events: []formats.Event{{Kind: "removed", Actor: "unknown", Selector: "/"}}, Complete: true}
			err = nil
		}
		if err != nil {
			s.Exec("INSERT OR IGNORE INTO coverage(source,object,position,reason) VALUES(?,?,?,?)", raw.Source, raw.Object, raw.Position, "normalizer_unsupported")
			held = append(held, raw.ID)
			continue
		}
		key := identity.Of([]any{raw.Source, raw.Object, raw.Generation, raw.Boundary})
		g := groups[key]
		if g == nil || g.complete {
			var previous []model.Block
			if g != nil {
				previous = append(append([]model.Block{}, g.previous...), g.blocks...)
				if len(previous) > 128 {
					previous = previous[len(previous)-128:]
				}
			}
			g = &group{source: raw.Source, object: raw.Object, generation: raw.Generation, boundary: raw.Boundary, document: raw.Document}
			g.previous = previous
			groups[key] = g
			order = append(order, g)
		}
		g.complete = g.complete || record.Complete
		for eventIndex, event := range record.Events {
			limit := min(8192, max(16, c.Normalization.ViewBytes/4))
			if event.Text == "" {
				event.Text = ""
			}
			for start := 0; start < len(event.Text) || start == 0; {
				end := min(start+limit, len(event.Text))
				for end < len(event.Text) && !utf8.RuneStart(event.Text[end]) {
					end--
				}
				if end == start && len(event.Text) > 0 {
					return errors.New("normalization window cannot hold UTF-8 text")
				}
				b := model.Block{RawID: raw.ID, Source: raw.Source, Object: raw.Object, Generation: raw.Generation, Boundary: raw.Boundary, Selector: event.Selector, Start: start, End: end, Kind: event.Kind, Actor: event.Actor, Text: event.Text[start:end], Tool: event.Tool, CallID: event.CallID, NativeID: event.NativeID, ParentID: event.ParentID, SourceTime: event.SourceTime}
				b.Ordinal = eventIndex
				b.Observed = raw.Observed
				b.Version = Version
				b.ID = identity.Of([]any{Version, raw.ID, event.Selector, start, end})
				if b.Kind == "tool_result" && b.CallID != "" {
					available := append(append([]model.Block{}, g.previous...), g.blocks...)
					for i := len(available) - 1; i >= 0; i-- {
						candidate := available[i]
						if candidate.Kind == "tool_call" && candidate.CallID == b.CallID {
							b.Required = append(b.Required, candidate.ID)
						}
					}
					if len(b.Required) == 0 {
						previous, err := s.Query("SELECT body FROM blocks WHERE source=? AND object=? AND generation=? AND boundary=? AND call_id=? ORDER BY seq DESC LIMIT 8", b.Source, b.Object, b.Generation, b.Boundary, b.CallID)
						if err != nil {
							return err
						}
						for _, p := range previous {
							var candidate model.Block
							if json.Unmarshal([]byte(p[0]), &candidate) == nil && candidate.Kind == "tool_call" {
								b.Required = append(b.Required, candidate.ID)
							}
						}
					}
					b.Missing = len(b.Required) == 0
				}
				if b.ParentID != "" {
					available := append(append([]model.Block{}, g.previous...), g.blocks...)
					found := false
					for i := len(available) - 1; i >= 0; i-- {
						if available[i].NativeID == b.ParentID {
							b.Required = appendUnique(b.Required, available[i].ID)
							found = true
							break
						}
					}
					if !found {
						previous, err := s.Query("SELECT body FROM blocks WHERE source=? AND object=? AND generation=? AND boundary=? ORDER BY seq DESC LIMIT 128", b.Source, b.Object, b.Generation, b.Boundary)
						if err != nil {
							return err
						}
						for _, row := range previous {
							var parent model.Block
							if json.Unmarshal([]byte(row[0]), &parent) != nil {
								return errors.New("corrupt normalized block")
							}
							if parent.NativeID == b.ParentID {
								b.Required = appendUnique(b.Required, parent.ID)
								break
							}
						}
					}
				}
				g.blocks = append(g.blocks, b)
				if end == len(event.Text) {
					break
				}
				start = end
			}
		}
		processed = append(processed, raw.ID)
	}
	var documents []model.Document
	var allBlocks []model.Block
	for _, g := range order {
		if len(g.blocks) == 0 {
			continue
		}
		existing, err := s.Query("SELECT body FROM blocks WHERE source=? AND object=? AND generation=? AND boundary=? ORDER BY seq DESC LIMIT 128", g.source, g.object, g.generation, g.boundary)
		if err != nil {
			return err
		}
		var previous []model.Block
		for i := len(existing) - 1; i >= 0; i-- {
			var b model.Block
			if json.Unmarshal([]byte(existing[i][0]), &b) != nil {
				return errors.New("corrupt normalized block")
			}
			previous = append(previous, b)
		}
		previous = append(previous, g.previous...)
		var prior []string
		if g.document && len(previous) == 0 {
			old, _ := s.Query("SELECT body FROM blocks WHERE source=? AND object=? AND generation=(SELECT MAX(generation) FROM blocks WHERE source=? AND object=? AND generation<?) ORDER BY seq DESC LIMIT 32", g.source, g.object, g.source, g.object, g.generation)
			for i := len(old) - 1; i >= 0; i-- {
				var b model.Block
				if json.Unmarshal([]byte(old[i][0]), &b) == nil {
					previous = append(previous, b)
					prior = append(prior, b.ID)
				}
			}
		}
		for offset := 0; offset < len(g.blocks); {
			var targets []string
			size := 0
			end := offset
			for end < len(g.blocks) && len(targets) < c.Screening.Targets {
				b := g.blocks[end]
				cost := len(storage.JSON(b)) + 128
				if len(targets) > 0 && size+cost > c.Normalization.ViewBytes/2 {
					break
				}
				targets = append(targets, b.ID)
				size += cost
				end++
			}
			d := model.Document{Source: g.source, Object: g.object, Targets: targets, Completeness: "open", Prior: prior}
			if g.complete {
				d.Completeness = "complete"
			}
			contextBytes := 0
			for i := len(previous) - 1; i >= 0; i-- {
				b := previous[i]
				cost := len(storage.JSON(b)) + 128
				if size+contextBytes+cost > c.Normalization.ViewBytes {
					break
				}
				d.Context = append([]string{b.ID}, d.Context...)
				contextBytes += cost
			}
			for _, b := range g.blocks[offset:end] {
				for _, required := range b.Required {
					if !contains(targets, required) && !contains(d.Context, required) {
						d.Context = append(d.Context, required)
					}
				}
			}
			var contextIDs []string
			for _, id := range d.Context {
				deferred, err := s.Query("SELECT target FROM decisions WHERE target=? AND decision='defer'", id)
				if err != nil {
					return err
				}
				if len(deferred) > 0 && len(d.Targets) < c.Screening.Targets {
					d.Targets = appendUnique(d.Targets, id)
				} else {
					contextIDs = append(contextIDs, id)
				}
			}
			d.Context = contextIDs
			d.InputDigest = identity.Of([]any{Version, d.Targets, d.Context, d.Prior})
			d.ID = identity.Of([]any{g.source, g.object, d.InputDigest})
			documents = append(documents, d)
			previous = append(previous, g.blocks[offset:end]...)
			offset = end
		}
		allBlocks = append(allBlocks, g.blocks...)
	}
	current, err := config.Current(c)
	if err != nil {
		return err
	}
	for _, id := range processed {
		raw, ok := policy.ReadRaw(s, current, id)
		source, exists := current.Source(raw.Source)
		if !ok || !exists || !source.Normalize {
			return errors.New("normalization policy changed")
		}
	}
	return s.Transaction(func(tx *storage.Tx) error {
		for _, b := range allBlocks {
			if _, err := tx.Exec("INSERT OR IGNORE INTO blocks(id,raw_id,source,object,generation,boundary,call_id,body) VALUES(?,?,?,?,?,?,?,?)", b.ID, b.RawID, b.Source, b.Object, b.Generation, b.Boundary, b.CallID, storage.JSON(b)); err != nil {
				return err
			}
		}
		for _, d := range documents {
			if _, err := tx.Exec("INSERT OR IGNORE INTO documents(id,source,object,body) VALUES(?,?,?,?)", d.ID, d.Source, d.Object, storage.JSON(d)); err != nil {
				return err
			}
		}
		for _, id := range processed {
			if _, err := tx.Exec("UPDATE raw SET normalized=1 WHERE id=?", id); err != nil {
				return err
			}
		}
		for _, id := range held {
			if _, err := tx.Exec("UPDATE raw SET normalized=-1 WHERE id=?", id); err != nil {
				return err
			}
		}
		return nil
	})
}
func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
func appendUnique(values []string, value string) []string {
	if !contains(values, value) {
		return append(values, value)
	}
	return values
}
func Render(blocks []model.Block, prior map[string]bool) string {
	var out strings.Builder
	for i := 0; i < len(blocks); {
		first := blocks[i]
		text := first.Text
		ids := []string{first.ID}
		end := first.End
		j := i + 1
		for j < len(blocks) {
			next := blocks[j]
			if next.RawID != first.RawID || next.Selector != first.Selector || next.Start != end || prior[next.ID] != prior[first.ID] {
				break
			}
			text += next.Text
			end = next.End
			ids = append(ids, next.ID)
			j++
		}
		var body strings.Builder
		body.WriteString("kind=" + first.Kind + "; actor=" + first.Actor)
		if first.Tool != "" {
			body.WriteString("; tool=" + first.Tool)
		}
		if first.SourceTime != "" {
			body.WriteString("; recorded_time=" + first.SourceTime)
		}
		if first.Observed != "" {
			body.WriteString("; observed_time=" + first.Observed)
		}
		if prior[first.ID] {
			body.WriteString("; prior source text, not a current assertion")
		}
		if first.Kind == "removed" {
			body.WriteString("; observed source removal, not proof of cancellation")
		}
		body.WriteString("\n")
		for _, id := range ids {
			body.WriteString("Source: senses://evidence/" + id + "\n")
		}
		body.WriteString("\n" + text)
		content := body.String()
		longest, run := 0, 0
		for _, character := range content {
			if character == '`' {
				run++
				longest = max(longest, run)
			} else {
				run = 0
			}
		}
		fence := strings.Repeat("`", max(3, longest+1))
		out.WriteString("## Evidence " + first.ID + "\n\n" + fence + "text\n" + content + "\n" + fence + "\n\n")
		i = j
	}
	return out.String()
}
