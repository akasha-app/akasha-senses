package runner

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"github.com/akasha-app/akasha-senses/internal/adapters"
	"github.com/akasha-app/akasha-senses/internal/collection"
	"github.com/akasha-app/akasha-senses/internal/config"
	"github.com/akasha-app/akasha-senses/internal/delivery"
	"github.com/akasha-app/akasha-senses/internal/identity"
	"github.com/akasha-app/akasha-senses/internal/llm"
	"github.com/akasha-app/akasha-senses/internal/model"
	"github.com/akasha-app/akasha-senses/internal/normalization"
	"github.com/akasha-app/akasha-senses/internal/policy"
	"github.com/akasha-app/akasha-senses/internal/screening"
	"github.com/akasha-app/akasha-senses/internal/storage"
)

type Runtime struct {
	Store    *storage.Store
	Config   config.Config
	Provider llm.Provider
}

func Open(root string, c config.Config, provider llm.Provider) (*Runtime, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	c = c.Canonicalized()
	for _, source := range c.Sources {
		if _, ok := adapters.Lookup(source.Kind); !ok {
			return nil, errors.New("unsupported source adapter")
		}
	}
	s, err := storage.Open(root)
	if err != nil {
		return nil, err
	}
	if err := s.SetQuota(c.Storage.QuotaBytes); err != nil {
		s.Close()
		return nil, err
	}
	r := &Runtime{Store: s, Config: c, Provider: provider}
	if provider == nil {
		r.Provider, err = llm.New(c)
		if err != nil {
			s.Close()
			return nil, err
		}
	}
	err = s.Transaction(func(tx *storage.Tx) error {
		if c.Delivery.InstanceID != "" {
			bound, err := tx.Query("SELECT value FROM meta WHERE key='destination_instance'")
			if err != nil {
				return err
			}
			if len(bound) > 0 && bound[0][0] != c.Delivery.InstanceID {
				return errors.New("destination instance changed; explicit reconciliation is required")
			}
			if _, err := tx.Exec("INSERT OR IGNORE INTO meta VALUES('destination_instance',?)", c.Delivery.InstanceID); err != nil {
				return err
			}
		}
		for _, source := range c.Sources {
			scope := identity.Of([]string{source.Kind, policy.Canonical(source.Root)})
			rows, err := tx.Query("SELECT scope FROM sources WHERE id=?", source.ID)
			if err != nil {
				return err
			}
			if len(rows) > 0 && rows[0][0] != scope {
				return errors.New("source scope changed")
			}
			if _, err := tx.Exec("INSERT OR IGNORE INTO sources(id,scope) VALUES(?,?)", source.ID, scope); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		s.Close()
		return nil, err
	}
	return r, nil
}
func (r *Runtime) Close() { r.Store.Close() }
func (r *Runtime) Retry(id string) error {
	release, err := r.Store.LockStage("ingest")
	if err != nil {
		return err
	}
	defer release()
	if err := r.refresh(); err != nil {
		return err
	}
	return delivery.Retry(r.Store, r.Config, id)
}
func (r *Runtime) refresh() error {
	c, err := config.Current(r.Config)
	if err == nil {
		previous, _ := r.Store.Query("SELECT value FROM meta WHERE key='active_policy'")
		if len(previous) == 0 || previous[0][0] != c.Digest() {
			err = r.Store.Transaction(func(tx *storage.Tx) error {
				if _, e := tx.Exec("UPDATE documents SET state='pending',failure=NULL WHERE state='policy_hold'"); e != nil {
					return e
				}
				if _, e := tx.Exec("UPDATE raw SET normalized=0 WHERE normalized=-1"); e != nil {
					return e
				}
				_, e := tx.Exec("INSERT INTO meta VALUES('active_policy',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", c.Digest())
				return e
			})
		}
		r.Config = c
	}
	return err
}
func (r *Runtime) Collect(ctx context.Context) error {
	release, err := r.Store.LockStage("collect")
	if err != nil {
		return err
	}
	defer release()
	if err := r.refresh(); err != nil {
		return err
	}
	return collection.Collect(ctx, r.Store, r.Config)
}
func (r *Runtime) Normalize(ctx context.Context) error {
	release, err := r.Store.LockStage("normalize")
	if err != nil {
		return err
	}
	defer release()
	if err := r.refresh(); err != nil {
		return err
	}
	return normalization.Normalize(ctx, r.Store, r.Config)
}
func (r *Runtime) Screen(ctx context.Context, rescreen bool) error {
	release, err := r.Store.LockStage("screen")
	if err != nil {
		return err
	}
	defer release()
	if err := r.refresh(); err != nil {
		return err
	}
	return (&screening.Engine{Store: r.Store, Config: r.Config, Provider: r.Provider}).Run(ctx, rescreen)
}
func (r *Runtime) Export(ctx context.Context) error {
	release, err := r.Store.LockStage("export")
	if err != nil {
		return err
	}
	defer release()
	if err := r.refresh(); err != nil {
		return err
	}
	return delivery.Export(ctx, r.Store, r.Config)
}
func (r *Runtime) Ingest(ctx context.Context) error {
	release, err := r.Store.LockStage("ingest")
	if err != nil {
		return err
	}
	defer release()
	if err := r.refresh(); err != nil {
		return err
	}
	return delivery.Ingest(ctx, r.Store, r.Config)
}
func (r *Runtime) Run(ctx context.Context) error {
	var failures []error
	for _, stage := range []func(context.Context) error{r.Collect, r.Normalize, func(ctx context.Context) error { return r.Screen(ctx, false) }, r.Export, r.Ingest} {
		if err := stage(ctx); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
func (r *Runtime) Raw(limit int) ([]model.Raw, error) {
	if err := r.refresh(); err != nil {
		return nil, err
	}
	if limit < 1 || limit > 1000 {
		return nil, errors.New("invalid read limit")
	}
	rows, err := r.Store.Query("SELECT id FROM raw ORDER BY seq LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	var records []model.Raw
	for _, row := range rows {
		if raw, ok := policy.ReadRaw(r.Store, r.Config, row[0]); ok {
			records = append(records, raw)
		}
	}
	return records, nil
}
func (r *Runtime) Publications() ([]model.Publication, error) { return delivery.Publications(r.Store) }
func (r *Runtime) Status() (map[string]int, error) {
	counts := map[string]int{}
	queries := map[string]string{"raw": "SELECT COUNT(*) FROM raw", "normalized": "SELECT COUNT(*) FROM raw WHERE normalized=1", "documents": "SELECT COUNT(*) FROM documents", "pending": "SELECT COUNT(*) FROM documents WHERE state='pending'", "kept": "SELECT COUNT(*) FROM decisions WHERE decision='keep'", "dropped": "SELECT COUNT(*) FROM decisions WHERE decision='drop'", "deferred": "SELECT COUNT(*) FROM decisions WHERE decision='defer'", "failed": "SELECT COUNT(*) FROM documents WHERE state='failed'", "policy_hold": "SELECT COUNT(*) FROM documents WHERE state='policy_hold'", "exported": "SELECT COUNT(*) FROM publications", "delivered": "SELECT COUNT(*) FROM publications WHERE state='delivered'", "delivery_pending": "SELECT COUNT(*) FROM publications WHERE state!='delivered'", "coverage": "SELECT COUNT(*) FROM coverage", "collection_pending": "SELECT (SELECT COUNT(*) FROM traversal)+(SELECT COUNT(*) FROM pending_files)"}
	for key, query := range queries {
		rows, err := r.Store.Query(query)
		if err != nil {
			return nil, err
		}
		counts[key] = int(storage.Number(rows[0][0]))
	}
	exhausted, err := r.Store.Query("SELECT COUNT(*) FROM publications JOIN delivery_attempts ON publication=publications.id WHERE state IN ('exported','fragmenting','prepared','unknown','registered') AND attempts>=?", r.Config.Screening.Attempts)
	if err != nil {
		return nil, err
	}
	counts["delivery_exhausted"] = int(storage.Number(exhausted[0][0]))
	return counts, nil
}
func (r *Runtime) Plan() (map[string]any, error) {
	counts, err := r.Status()
	if err != nil {
		return nil, err
	}
	return map[string]any{"counts": counts, "inference": false, "model": r.Config.LLM.Model, "max_calls": r.Config.Screening.MaxCalls, "max_input_bytes": r.Config.Screening.MaxRunInputBytes, "estimated_job_upper_bound": counts["pending"], "estimate_note": "Before rule evaluation and contextual packing; not a price or timing guarantee."}, nil
}
func (r *Runtime) Resolve(source string) (map[string]any, error) {
	if err := r.refresh(); err != nil {
		return nil, err
	}
	if strings.HasPrefix(source, "senses://raw/") {
		return r.resolveRawBody(source)
	}
	if strings.HasPrefix(source, "senses://evidence/") {
		id := strings.TrimPrefix(source, "senses://evidence/")
		block, ok := policy.ReadBlock(r.Store, r.Config, id)
		if !ok {
			return nil, errors.New("evidence unavailable")
		}
		raw, ok := policy.ReadRaw(r.Store, r.Config, block.RawID)
		if !ok {
			return nil, errors.New("evidence unavailable")
		}
		return map[string]any{"block": block, "raw": raw}, nil
	}
	rows, err := r.Store.Query("SELECT body FROM publications WHERE json_extract(body,'$.key')=? OR id=?", source, source)
	if err != nil || len(rows) == 0 {
		return nil, errors.New("unknown publication source")
	}
	var publication model.Publication
	if json.Unmarshal([]byte(rows[0][0]), &publication) != nil {
		return nil, errors.New("corrupt publication")
	}
	for _, id := range publication.Dependencies {
		if _, ok := policy.ReadBlock(r.Store, r.Config, id); !ok {
			return nil, errors.New("evidence unavailable")
		}
	}
	var blocks []model.Block
	rawIDs := map[string]bool{}
	var records []model.Raw
	for _, id := range append(append([]string{}, publication.Targets...), publication.Support...) {
		block, ok := policy.ReadBlock(r.Store, r.Config, id)
		if !ok {
			return nil, errors.New("evidence unavailable")
		}
		blocks = append(blocks, block)
		if !rawIDs[block.RawID] {
			raw, ok := policy.ReadRaw(r.Store, r.Config, block.RawID)
			if !ok {
				return nil, errors.New("evidence unavailable")
			}
			records = append(records, raw)
			rawIDs[block.RawID] = true
		}
	}
	result := map[string]any{"publication": publication, "blocks": blocks, "raw": records}
	if len(storage.JSON(result)) > 16<<20 {
		return nil, errors.New("evidence response exceeds size limit")
	}
	return result, nil
}
func (r *Runtime) Root() string { return filepath.Dir(filepath.Dir(r.Store.Path)) }
