package collection

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/akasha-app/akasha-senses/internal/legacy/adapters"
	"github.com/akasha-app/akasha-senses/internal/legacy/model"
)

type Source = model.Source
type Observation = model.Observation
type ObjectState = model.ObjectState
type Checkpoint = model.Checkpoint
type Page = adapters.Page
type Budget = adapters.Budget

type Collector struct {
	Config        *model.Config
	State         *model.State
	Readers       map[string]adapters.ReaderFactory
	RefreshPolicy func() error
	Allowed       func(model.Observation) bool
	DeniedPath    func(string) bool
	Append        func(model.Observation)
	Save          func() error
}

func (a *Collector) refreshPolicy() error            { return a.RefreshPolicy() }
func (a *Collector) eligible(o Observation) bool     { return a.Allowed(o) }
func (a *Collector) pathDenied(path string) bool     { return a.DeniedPath(path) }
func (a *Collector) appendObservation(o Observation) { a.Append(o) }
func (a *Collector) gap(source, reason string) {
	a.State.Gaps = append(a.State.Gaps, model.Gap{Source: source, Reason: reason})
}
func (a *Collector) save() error { return a.Save() }
func (a *Collector) adapterContext() *adapters.Context {
	return &adapters.Context{Config: a.Config, State: a.State, Allowed: a.Allowed, DeniedPath: a.DeniedPath, Append: a.Append, ReportGap: a.gap}
}
func digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func (a *Collector) Collect() error {
	if err := a.refreshPolicy(); err != nil {
		return err
	}
	initialObservations := len(a.State.Observations)
	a.State.Gaps = nil
	a.State.Omissions = map[string]int{}
	a.State.CollectionLimited = map[string]bool{}
	if a.State.ScanCursor == nil {
		a.State.ScanCursor = map[string]string{}
	}
	files, scanBytes := 0, 0
	fileLimit := a.Config.CollectFiles
	if fileLimit == 0 {
		fileLimit = 1000
	}
	byteLimit := a.Config.CollectBytes
	if byteLimit == 0 {
		byteLimit = 64 << 20
	}
	for offset := 0; offset < len(a.Config.Sources); offset++ {
		s := a.Config.Sources[(a.State.SourceOffset+offset)%len(a.Config.Sources)]
		if factory := a.Readers[s.Kind]; factory != nil {
			reader, factoryErr := factory(s)
			if factoryErr != nil {
				a.gap(s.ID, "adapter configuration failed")
				continue
			}
			after := a.State.AdapterCheckpoint[s.ID]
			page, readErr := reader.Next(context.Background(), after, Budget{Items: a.Config.MaxItems, Bytes: byteLimit - scanBytes})
			if readErr != nil {
				a.gap(s.ID, "adapter read failed")
				continue
			}
			if err := a.CommitPage(s, after, page); err != nil {
				a.gap(s.ID, "adapter page rejected")
			}
			a.State.CollectionLimited[s.ID] = page.More
			continue
		}
		adapter, ok := adapters.Lookup(s.Kind)
		if !ok {
			a.gap(s.ID, "unsupported adapter")
			continue
		}
		if a.pathDenied(s.Root) {
			continue
		}
		info, err := os.Lstat(s.Root)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			a.gap(s.ID, "root unavailable or unsupported")
			continue
		}
		visited := map[string]bool{}
		type job struct{ path, object string }
		var jobs []job
		err = filepath.WalkDir(s.Root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if a.pathDenied(path) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			if d.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(path))
			if ext != adapter.Extension() {
				return nil
			}
			rel, _ := filepath.Rel(s.Root, path)
			object := s.ID + ":" + digest([]byte(rel))
			visited[object] = true
			jobs = append(jobs, job{path, object})
			return nil
		})
		start := 0
		for i, j := range jobs {
			if j.path <= a.State.ScanCursor[s.ID] {
				start = i + 1
			}
		}
		for i := 0; i < len(jobs); i++ {
			if err := a.refreshPolicy(); err != nil {
				return err
			}
			if files >= fileLimit {
				a.State.CollectionLimited[s.ID] = true
				break
			}
			j := jobs[(start+i)%len(jobs)]
			info, statErr := os.Lstat(j.path)
			if statErr != nil {
				a.gap(s.ID, "file unavailable")
				continue
			}
			if scanBytes+int(info.Size()) > byteLimit {
				a.State.CollectionLimited[s.ID] = true
				continue
			}
			files++
			scanBytes += int(info.Size())
			b, readErr := adapters.ReadStableFile(j.path)
			if readErr != nil {
				a.gap(s.ID, "file unreadable, unstable or unsupported")
				continue
			}
			adapter.Process(a.adapterContext(), s, j.object, j.path, b)
			a.State.ScanCursor[s.ID] = j.path
		}
		if err != nil {
			a.gap(s.ID, "enumeration incomplete")
		} else {
			adapter.Complete(a.adapterContext(), s, visited)
		}
	}
	if len(a.Config.Sources) > 0 {
		a.State.SourceOffset = (a.State.SourceOffset + 1) % len(a.Config.Sources)
	}
	if err := a.refreshPolicy(); err != nil {
		return err
	}
	kept := a.State.Observations[:initialObservations]
	for _, o := range a.State.Observations[initialObservations:] {
		if a.eligible(o) {
			kept = append(kept, o)
		}
	}
	a.State.Observations = kept
	if err := a.save(); err != nil {
		return err
	}
	if len(a.State.Gaps) > 0 {
		return errors.New("collection incomplete; inspect status for coverage gaps")
	}
	return nil
}

func (a *Collector) CommitPage(s Source, after Checkpoint, page Page) error {
	if page.More && page.Next == after {
		return errors.New("adapter made no progress")
	}
	if a.State.AdapterCheckpoint == nil {
		a.State.AdapterCheckpoint = map[string]Checkpoint{}
	}
	for _, c := range page.Candidates {
		if c.Occurrence == "" || c.Observation.Object == "" || !c.PolicyKnown {
			return errors.New("adapter identity or policy inputs unknown")
		}
		raw, _ := json.Marshal(c)
		key := s.ID + ":native:" + c.Occurrence
		if old, ok := a.State.Objects[key]; ok && old.Digest != digest(raw) {
			return errors.New("adapter occurrence conflict")
		}
	}
	for _, c := range page.Candidates {
		raw, _ := json.Marshal(c)
		key := s.ID + ":native:" + c.Occurrence
		if _, ok := a.State.Objects[key]; ok {
			continue
		}
		o := c.Observation
		o.Source = s.ID
		o.Object = s.ID + ":object:" + o.Object
		a.State.Objects[key] = ObjectState{Digest: digest(raw)}
		if a.eligible(o) {
			a.appendObservation(o)
		}
	}
	a.State.Gaps = append(a.State.Gaps, page.Gaps...)
	a.State.AdapterCheckpoint[s.ID] = page.Next
	return a.save()
}
