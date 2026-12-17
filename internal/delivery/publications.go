package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"

	"github.com/akasha-app/akasha-senses/internal/config"
	"github.com/akasha-app/akasha-senses/internal/identity"
	"github.com/akasha-app/akasha-senses/internal/model"
	"github.com/akasha-app/akasha-senses/internal/normalization"
	"github.com/akasha-app/akasha-senses/internal/policy"
	"github.com/akasha-app/akasha-senses/internal/storage"
)

func Destination(s *storage.Store, c config.Config) string {
	return identity.Of([]string{filepath.Dir(filepath.Dir(s.Path)), c.Delivery.InstanceID})
}
func Publications(s *storage.Store) ([]model.Publication, error) {
	rows, err := s.Query("SELECT body FROM publications ORDER BY id")
	if err != nil {
		return nil, err
	}
	var values []model.Publication
	for _, row := range rows {
		var p model.Publication
		if json.Unmarshal([]byte(row[0]), &p) != nil {
			return nil, errors.New("corrupt publication")
		}
		values = append(values, p)
	}
	return values, nil
}
func Export(ctx context.Context, s *storage.Store, c config.Config) error {
	sources, args := storage.List(c.SourceIDs(func(source config.Source) bool { return source.Deliver }))
	cursorRows, err := s.Query("SELECT value FROM meta WHERE key='export_cursor'")
	if err != nil {
		return err
	}
	cursor := ""
	if len(cursorRows) > 0 {
		cursor = cursorRows[0][0]
	}
	rows, err := s.Query("SELECT DISTINCT document FROM decisions JOIN documents ON documents.id=decisions.document WHERE decision='keep' AND exported=0 AND source IN "+sources+" ORDER BY CASE WHEN document>? THEN 0 ELSE 1 END,document LIMIT ?", append(args, cursor, c.Runner.Publications)...)
	if err != nil {
		return err
	}
	var failures []error
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		// Holds must remain resumable without occupying every subsequent work page.
		if _, err := s.Exec("INSERT INTO meta VALUES('export_cursor',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", row[0]); err != nil {
			return err
		}
		current, err := config.Current(c)
		if err != nil {
			return err
		}
		c = current
		docRows, err := s.Query("SELECT body FROM documents WHERE id=?", row[0])
		if err != nil || len(docRows) == 0 {
			return errors.New("missing selection document")
		}
		var document model.Document
		if json.Unmarshal([]byte(docRows[0][0]), &document) != nil {
			return errors.New("corrupt document")
		}
		source, ok := c.Source(document.Source)
		if !ok || !source.Deliver {
			continue
		}
		if c.Delivery.InstanceID == "" {
			failures = append(failures, errors.New("delivery instance_id is required"))
			continue
		}
		decisions, err := s.Query("SELECT target,support,assessment FROM decisions WHERE document=? AND decision='keep' AND exported=0 ORDER BY target", document.ID)
		if err != nil {
			return err
		}
		publication := model.Publication{Source: document.Source, Destination: Destination(s, c), Connect: c.Delivery.Connect, Prior: document.Prior, State: "exported"}
		selected := map[string]bool{}
		targetIDs := map[string]bool{}
		allDependencies := map[string]bool{}
		assessmentIDs := map[string]bool{}
		var originalTargets []string
		eligible := true
		var retain func(string, bool) error
		retain = func(id string, target bool) error {
			if target {
				targetIDs[id] = true
			}
			if selected[id] {
				return nil
			}
			block, ok := policy.ReadBlock(s, c, id)
			if !ok {
				return errors.New("publication evidence is unavailable")
			}
			selected[id] = true
			for _, required := range block.Required {
				if err := retain(required, false); err != nil {
					return err
				}
			}
			return nil
		}
		for _, decision := range decisions {
			block, ok := policy.ReadBlock(s, c, decision[0])
			if !ok {
				eligible = false
				break
			}
			reserved, err := s.Query("SELECT start,end FROM admissions WHERE raw_id=? AND selector=? AND destination=? ORDER BY start", block.RawID, block.Selector, publication.Destination)
			if err != nil {
				return err
			}
			ranges := [][2]int{{block.Start, block.End}}
			for _, reservation := range reserved {
				start, end := int(storage.Number(reservation[0])), int(storage.Number(reservation[1]))
				if block.Start == block.End && start == block.Start && end == block.End {
					ranges = nil
					break
				}
				var remaining [][2]int
				for _, span := range ranges {
					if end <= span[0] || start >= span[1] {
						remaining = append(remaining, span)
						continue
					}
					if start > span[0] {
						remaining = append(remaining, [2]int{span[0], start})
					}
					if end < span[1] {
						remaining = append(remaining, [2]int{end, span[1]})
					}
				}
				ranges = remaining
			}
			if len(ranges) == 0 {
				s.Exec("UPDATE decisions SET exported=1 WHERE target=?", block.ID)
				continue
			}
			for _, span := range ranges {
				part := block
				part.Start, part.End = span[0], span[1]
				part.Text = block.Text[span[0]-block.Start : span[1]-block.Start]
				part.ID = identity.Of([]any{part.Version, part.RawID, part.Selector, part.Start, part.End})
				if part.ID != block.ID {
					if _, err := s.Exec("INSERT OR IGNORE INTO blocks(id,raw_id,source,object,generation,boundary,call_id,body) VALUES(?,?,?,?,?,?,?,?)", part.ID, part.RawID, part.Source, part.Object, part.Generation, part.Boundary, part.CallID, storage.JSON(part)); err != nil {
						return err
					}
				}
				if err := retain(part.ID, true); err != nil {
					eligible = false
					break
				}
			}
			originalTargets = append(originalTargets, block.ID)
			var support []string
			if json.Unmarshal([]byte(decision[1]), &support) != nil {
				return errors.New("corrupt support")
			}
			for _, id := range support {
				if err := retain(id, false); err != nil {
					eligible = false
					break
				}
			}
			assessmentIDs[decision[2]] = true
			assessments, err := s.Query("SELECT body FROM assessments WHERE id=?", decision[2])
			if err != nil || len(assessments) != 1 {
				return errors.New("missing assessment")
			}
			var assessment model.Assessment
			if json.Unmarshal([]byte(assessments[0][0]), &assessment) != nil {
				return errors.New("corrupt assessment")
			}
			requests, err := s.Query("SELECT body FROM requests WHERE id=?", assessment.RequestID)
			if err != nil || len(requests) != 1 || json.Unmarshal([]byte(requests[0][0]), &assessment.Request) != nil || identity.Of(assessment.Request) != assessment.RequestID {
				return errors.New("missing or corrupt assessment input")
			}
			for _, input := range assessment.Request.Documents {
				for _, b := range input.Blocks {
					allDependencies[b.ID] = true
					if _, ok := policy.ReadBlock(s, c, b.ID); !ok {
						eligible = false
					}
				}
			}
		}
		if !eligible {
			failures = append(failures, errors.New("export policy hold"))
			continue
		}
		if len(targetIDs) == 0 {
			continue
		}
		var blocks []model.Block
		for id := range selected {
			block, ok := policy.ReadBlock(s, c, id)
			if !ok {
				eligible = false
				break
			}
			blocks = append(blocks, block)
			if targetIDs[id] {
				publication.Targets = append(publication.Targets, id)
			} else {
				publication.Support = append(publication.Support, id)
			}
		}
		if !eligible {
			continue
		}
		sort.Slice(blocks, func(i, j int) bool {
			a, b := blocks[i], blocks[j]
			if a.Object != b.Object {
				return a.Object < b.Object
			}
			rawA, _ := policy.ReadRaw(s, c, a.RawID)
			rawB, _ := policy.ReadRaw(s, c, b.RawID)
			if a.Generation != b.Generation {
				return a.Generation < b.Generation
			}
			if rawA.Position != rawB.Position {
				return rawA.Position < rawB.Position
			}
			if a.Ordinal != b.Ordinal {
				return a.Ordinal < b.Ordinal
			}
			if a.Selector != b.Selector {
				return a.Selector < b.Selector
			}
			return a.Start < b.Start
		})
		for id := range allDependencies {
			publication.Dependencies = append(publication.Dependencies, id)
		}
		for id := range assessmentIDs {
			publication.Assessments = append(publication.Assessments, id)
		}
		sort.Strings(publication.Targets)
		sort.Strings(publication.Support)
		sort.Strings(publication.Dependencies)
		sort.Strings(publication.Assessments)
		prior := map[string]bool{}
		for _, id := range document.Prior {
			prior[id] = true
		}
		markdown := []byte(normalization.Render(blocks, prior))
		if len(markdown) == 0 || len(markdown) > c.Delivery.MaxBytes {
			failures = append(failures, errors.New("publication size hold"))
			continue
		}
		publication.Digest = identity.Hash(markdown)
		publication.ID = identity.Of([]any{publication.Targets, publication.Assessments, publication.Destination})
		publication.Path = filepath.Join(filepath.Dir(s.Path), "publications", publication.ID, "document.md")
		if err := writeImmutable(publication.Path, markdown); err != nil {
			return err
		}
		err = s.Transaction(func(tx *storage.Tx) error {
			for id := range targetIDs {
				var block model.Block
				for _, candidate := range blocks {
					if candidate.ID == id {
						block = candidate
					}
				}
				overlaps, e := tx.Query("SELECT publication FROM admissions WHERE raw_id=? AND selector=? AND destination=? AND start<? AND end>?", block.RawID, block.Selector, publication.Destination, block.End, block.Start)
				if e != nil {
					return e
				}
				if len(overlaps) > 0 {
					return errors.New("publication reservation changed")
				}
				if _, e := tx.Exec("INSERT INTO admissions VALUES(?,?,?,?,?,?,?)", block.RawID, block.Selector, block.Start, block.End, publication.Destination, publication.ID, "reserved"); e != nil {
					return e
				}
			}
			if _, e := tx.Exec("INSERT INTO publications VALUES(?,?,?,?,?)", publication.ID, publication.Source, storage.JSON(publication), publication.State, len(markdown)); e != nil {
				return e
			}
			for _, id := range originalTargets {
				if _, e := tx.Exec("UPDATE decisions SET exported=1 WHERE target=?", id); e != nil {
					return e
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if err := writeImmutable(filepath.Join(filepath.Dir(publication.Path), "manifest.json"), []byte(storage.JSON(publication))); err != nil {
			return err
		}
	}
	return errors.Join(failures...)
}
func writeImmutable(path string, data []byte) error {
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("publication directory is not private storage")
	}
	fd, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, os.ErrExist) {
		info, e := os.Lstat(path)
		if e != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
			return errors.New("invalid publication file")
		}
		existing, e := os.ReadFile(path)
		if e != nil || identity.Hash(existing) != identity.Hash(data) {
			return errors.New("immutable publication conflict")
		}
		return nil
	}
	if err != nil {
		return err
	}
	if _, err = fd.Write(data); err == nil {
		err = fd.Sync()
	}
	closeErr := fd.Close()
	if err != nil {
		return err
	}
	return closeErr
}
