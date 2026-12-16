package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/akasha-app/akasha-senses/internal/codec"
	"github.com/akasha-app/akasha-senses/internal/config"
	"github.com/akasha-app/akasha-senses/internal/identity"
	"github.com/akasha-app/akasha-senses/internal/model"
	"github.com/akasha-app/akasha-senses/internal/policy"
	"github.com/akasha-app/akasha-senses/internal/storage"
)

func Ingest(ctx context.Context, s *storage.Store, c config.Config) error {
	sources, args := storage.List(c.SourceIDs(func(source config.Source) bool { return source.Deliver }))
	states := "state IN ('exported','fragmenting','prepared','unknown','registered')"
	exhausted, err := s.Query("SELECT COUNT(*) FROM publications JOIN delivery_attempts ON publication=publications.id WHERE "+states+" AND source IN "+sources+" AND attempts>=?", append(args, c.Screening.Attempts)...)
	if err != nil {
		return err
	}
	cursorRows, err := s.Query("SELECT value FROM meta WHERE key='delivery_cursor'")
	if err != nil {
		return err
	}
	cursor := ""
	if len(cursorRows) > 0 {
		cursor = cursorRows[0][0]
	}
	rows, err := s.Query("SELECT id FROM publications JOIN delivery_attempts ON publication=publications.id WHERE "+states+" AND source IN "+sources+" AND attempts<? ORDER BY CASE WHEN id>? THEN 0 ELSE 1 END,id LIMIT ?", append(args, c.Screening.Attempts, cursor, c.Runner.Publications)...)
	if err != nil {
		return err
	}
	var failures []error
	if len(exhausted) > 0 && storage.Number(exhausted[0][0]) > 0 {
		failures = append(failures, errors.New("delivery retry exhausted"))
	}
	for _, row := range rows {
		bodies, err := s.Query("SELECT body FROM publications WHERE id=?", row[0])
		if err != nil {
			return err
		}
		if len(bodies) != 1 {
			return errors.New("missing outbox publication")
		}
		var p model.Publication
		if json.Unmarshal([]byte(bodies[0][0]), &p) != nil {
			return errors.New("corrupt outbox")
		}
		if _, err := s.Exec("INSERT INTO meta VALUES('delivery_cursor',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", p.ID); err != nil {
			return err
		}
		current, err := config.Current(c)
		if err != nil {
			return err
		}
		c = current
		if p.Destination != Destination(s, c) || !eligible(s, c, p) {
			p.Failure = "destination_or_policy_hold"
			save(s, p)
			failures = append(failures, errors.New("delivery held"))
			continue
		}
		if p.Attempts >= c.Screening.Attempts {
			p.Failure = "attempts_exhausted"
			save(s, p)
			failures = append(failures, errors.New("delivery retry exhausted"))
			continue
		}
		executable, err := exec.LookPath(c.Delivery.Cortex)
		if err != nil {
			failures = append(failures, errors.New("Cortex executable unavailable"))
			continue
		}
		binary, err := os.ReadFile(executable)
		if err != nil {
			return err
		}
		digest := identity.Hash(binary)
		binding, _ := s.Query("SELECT value FROM meta WHERE key=?", "cortex_binary:"+p.Destination)
		if len(binding) > 0 && binding[0][0] != digest || p.BinaryDigest != "" && p.BinaryDigest != digest {
			p.Failure = "binary_changed"
			save(s, p)
			failures = append(failures, errors.New("Cortex binary changed"))
			continue
		}
		p.Attempts++
		if err := save(s, p); err != nil {
			return err
		}
		if len(p.Batch) == 0 {
			info, err := os.Lstat(p.Path)
			if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
				return errors.New("invalid publication path")
			}
			canonical, err := filepath.EvalSymlinks(p.Path)
			if err != nil || canonical != p.Path {
				return errors.New("publication canonical path changed")
			}
			data, err := os.ReadFile(p.Path)
			if err != nil || identity.Hash(data) != p.Digest {
				return errors.New("publication bytes changed")
			}
			p.BinaryDigest = digest
			p.State = "fragmenting"
			if err := save(s, p); err != nil {
				return err
			}
			batch, _, err := command(ctx, executable, []string{"fragment", p.Path}, nil, filepath.Dir(filepath.Dir(s.Path)), 16<<20, c.Screening.TimeoutSeconds)
			if err != nil {
				p.State = "exported"
				p.Failure = "fragment_failed"
				save(s, p)
				failures = append(failures, errors.New("Cortex fragment failed"))
				continue
			}
			var envelope struct {
				Key     string          `json:"key"`
				Changes json.RawMessage `json:"changes"`
			}
			if codec.Decode(batch, &envelope) != nil || !strings.HasPrefix(envelope.Key, "md:") || len(envelope.Changes) == 0 {
				p.State = "held"
				p.Failure = "invalid_fragment_batch"
				save(s, p)
				return errors.New("invalid Cortex fragment batch")
			}
			p.Batch = batch
			p.Key = envelope.Key
			p.State = "prepared"
			p.Failure = ""
			if err := s.Transaction(func(tx *storage.Tx) error {
				old, err := tx.Query("SELECT value FROM meta WHERE key=?", "cortex_binary:"+p.Destination)
				if err != nil {
					return err
				}
				if len(old) > 0 && old[0][0] != digest {
					return errors.New("binary binding changed")
				}
				if _, err := tx.Exec("INSERT OR IGNORE INTO meta VALUES(?,?)", "cortex_binary:"+p.Destination, digest); err != nil {
					return err
				}
				_, err = tx.Exec("UPDATE publications SET body=?,state=? WHERE id=?", storage.JSON(p), p.State, p.ID)
				return err
			}); err != nil {
				return err
			}
		}
		current, err = config.Current(c)
		if err != nil || !eligible(s, current, p) {
			failures = append(failures, errors.New("delivery policy changed"))
			continue
		}
		p.State = "unknown"
		if err := save(s, p); err != nil {
			return err
		}
		stdout, _, processErr := command(ctx, executable, []string{"mutate", "--connect", p.Connect}, p.Batch, filepath.Dir(filepath.Dir(s.Path)), 1<<20, c.Screening.TimeoutSeconds)
		receipt, association, err := receipts(stdout, p.Key, p.Connect)
		if receipt != nil {
			p.Receipt = receipt
			p.State = "registered"
		}
		if processErr == nil && err == nil {
			p.Association = association
			p.State = "delivered"
			p.Failure = ""
		} else {
			p.Failure = "unknown_outcome"
			var response struct {
				Error string `json:"error"`
			}
			if json.Unmarshal(stdout, &response) == nil && (response.Error == "source_changed" || response.Error == "retired_id" || response.Error == "invalid_request") {
				p.State = "held"
				p.Failure = response.Error
			}
			failures = append(failures, errors.New("Cortex delivery incomplete"))
		}
		if err := save(s, p); err != nil {
			return err
		}
		if p.State == "delivered" {
			s.Exec("UPDATE admissions SET state='admitted' WHERE publication=?", p.ID)
		}
	}
	return errors.Join(failures...)
}
func eligible(s *storage.Store, c config.Config, p model.Publication) bool {
	source, ok := c.Source(p.Source)
	if !ok || !source.Deliver {
		return false
	}
	for _, id := range append(append(append([]string{}, p.Dependencies...), p.Targets...), p.Support...) {
		if _, ok := policy.ReadBlock(s, c, id); !ok {
			return false
		}
	}
	return true
}
func save(s *storage.Store, p model.Publication) error {
	_, err := s.Exec("UPDATE publications SET body=?,state=? WHERE id=?", storage.JSON(p), p.State, p.ID)
	return err
}
func receipts(data []byte, key, method string) (json.RawMessage, json.RawMessage, error) {
	var receipt, association json.RawMessage
	var registeredVersion uint64
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal([]byte(line), &fields) != nil {
			return receipt, nil, errors.New("invalid Cortex response")
		}
		if _, ok := fields["key"]; ok {
			var r struct {
				Key     string `json:"key"`
				Version uint64 `json:"version"`
				Applied *bool  `json:"applied"`
			}
			if codec.Decode([]byte(line), &r) != nil || r.Key != key || r.Applied == nil || receipt != nil {
				return nil, nil, errors.New("mismatched receipt")
			}
			receipt = []byte(line)
			registeredVersion = r.Version
		} else if _, ok := fields["method"]; ok {
			var a struct {
				Method    string `json:"method"`
				Version   uint64 `json:"version"`
				Created   int    `json:"created"`
				Pending   int    `json:"pending"`
				Processed *int   `json:"processed"`
			}
			if codec.Decode([]byte(line), &a) != nil || receipt == nil || a.Version < registeredVersion || a.Pending < 0 || a.Created < 0 || a.Processed != nil && *a.Processed < 0 || a.Method != method || association != nil || method != "defer" && a.Pending != 0 {
				return receipt, nil, errors.New("incomplete associations")
			}
			association = []byte(line)
		} else {
			return receipt, nil, errors.New("unexpected Cortex output")
		}
	}
	if receipt == nil || association == nil {
		return receipt, association, errors.New("missing receipt or association report")
	}
	return receipt, association, nil
}

type bounded struct {
	strings.Builder
	limit int
}

func (b *bounded) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.limit {
		return 0, errors.New("process output limit")
	}
	return b.Builder.Write(p)
}
func command(ctx context.Context, executable string, args []string, input []byte, root string, limit, seconds int) ([]byte, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(seconds)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Env = append(os.Environ(), "AKASHA_DATA="+root)
	cmd.Stdin = strings.NewReader(string(input))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	out, errout := &bounded{limit: limit}, &bounded{limit: 64 << 10}
	cmd.Stdout = out
	cmd.Stderr = errout
	err := cmd.Run()
	return []byte(out.String()), []byte(errout.String()), err
}
func readBounded(path string, limit int64) ([]byte, error) {
	fd, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer fd.Close()
	data, err := io.ReadAll(io.LimitReader(fd, limit+1))
	if len(data) > int(limit) {
		return nil, errors.New("file exceeds limit")
	}
	return data, err
}
