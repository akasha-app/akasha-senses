package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/akasha-app/akasha-senses/internal/codec"
	"github.com/akasha-app/akasha-senses/internal/identity"
	"github.com/akasha-app/akasha-senses/internal/pathutil"
)

type Source struct {
	ID               string   `json:"id"`
	Kind             string   `json:"kind"`
	Root             string   `json:"root"`
	Collect          bool     `json:"collect"`
	Normalize        bool     `json:"normalize"`
	Screen           bool     `json:"screen"`
	Deliver          bool     `json:"deliver"`
	RemoteCategories []string `json:"remote_categories,omitempty"`
}
type Policy struct {
	ExcludePaths []string `json:"exclude_paths"`
	ExcludeTools []string `json:"exclude_tools"`
	ExcludeText  []string `json:"exclude_text"`
}
type Rule struct {
	Kind     string `json:"kind,omitempty"`
	Actor    string `json:"actor,omitempty"`
	Contains string `json:"contains,omitempty"`
	Decision string `json:"decision"`
}
type Normalization struct {
	ViewBytes   int `json:"view_bytes"`
	IdleSeconds int `json:"idle_seconds"`
}
type Screening struct {
	Criterion        string `json:"criterion"`
	Default          string `json:"default"`
	Rules            []Rule `json:"rules"`
	Workers          int    `json:"workers"`
	MaxCalls         int    `json:"max_calls"`
	MaxRunInputBytes int    `json:"max_run_input_bytes"`
	RequestBytes     int    `json:"request_bytes"`
	OutputBytes      int    `json:"output_bytes"`
	Documents        int    `json:"documents"`
	Targets          int    `json:"targets"`
	Attempts         int    `json:"attempts"`
	TimeoutSeconds   int    `json:"timeout_seconds"`
}
type LLM struct {
	Provider   string `json:"provider"`
	Mode       string `json:"mode"`
	Model      string `json:"model"`
	Effort     string `json:"reasoning_effort"`
	Executable string `json:"executable"`
}
type Delivery struct {
	Cortex     string `json:"cortex"`
	InstanceID string `json:"instance_id"`
	Connect    string `json:"connect"`
	MaxBytes   int    `json:"max_bytes"`
}
type Storage struct {
	QuotaBytes int64 `json:"quota_bytes"`
}
type Runner struct {
	ScanSeconds      int `json:"scan_seconds"`
	CollectFiles     int `json:"collect_files"`
	CollectBytes     int `json:"collect_bytes"`
	NormalizeRecords int `json:"normalize_records"`
	Publications     int `json:"publications"`
}
type Config struct {
	Path          string        `json:"-"`
	Version       int           `json:"version"`
	Sources       []Source      `json:"sources"`
	Policy        Policy        `json:"policy"`
	Normalization Normalization `json:"normalization"`
	Screening     Screening     `json:"screening"`
	LLM           LLM           `json:"llm"`
	Delivery      Delivery      `json:"delivery"`
	Storage       Storage       `json:"storage"`
	Runner        Runner        `json:"runner"`
}

func Default() Config {
	return Config{Version: 2, Normalization: Normalization{ViewBytes: 32768, IdleSeconds: 60}, Screening: Screening{Criterion: "Keep potentially useful observations, changes, corrections, constraints, preferences and outcomes. Preserve scope, attribution and uncertainty. Select source evidence and required context; do not invent or paraphrase facts.", Default: "model", Workers: 4, MaxCalls: 100, MaxRunInputBytes: 4 << 20, RequestBytes: 64 << 10, OutputBytes: 64 << 10, Documents: 8, Targets: 64, Attempts: 3, TimeoutSeconds: 120}, LLM: LLM{Provider: "", Mode: "local", Model: "gpt-6-luna", Effort: "low", Executable: "codex"}, Delivery: Delivery{Cortex: "akasha-cortex", Connect: "lexical", MaxBytes: 1 << 20}, Runner: Runner{CollectFiles: 1000, CollectBytes: 64 << 20, NormalizeRecords: 1000, Publications: 100, ScanSeconds: 60}}
}
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, errors.New("cannot read configuration")
	}
	c := Default()
	c.Version = 0
	if err = codec.Decode(data, &c); err != nil {
		return c, errors.New("invalid configuration")
	}
	c.Path = path
	if err := c.Validate(); err != nil {
		return c, err
	}
	return c.Canonicalized(), nil
}
func (c Config) Validate() error {
	if c.Version != 2 || len(c.Sources) == 0 || c.Storage.QuotaBytes < 4<<20 {
		return errors.New("version 2, sources and a storage quota of at least 4 MiB are required")
	}
	ids := map[string]bool{}
	for _, s := range c.Sources {
		if s.ID == "" || strings.ContainsAny(s.ID, ":/\\ ") || ids[s.ID] || !filepath.IsAbs(s.Root) {
			return errors.New("invalid source identity or absolute root")
		}
		ids[s.ID] = true
	}
	for _, p := range c.Policy.ExcludePaths {
		if !filepath.IsAbs(p) {
			return errors.New("exclusion paths must be absolute")
		}
	}
	if c.LLM.Mode != "local" && c.LLM.Mode != "remote" {
		return errors.New("invalid inference mode")
	}
	if c.LLM.Provider == "codex" && c.LLM.Mode != "remote" {
		return errors.New("Codex CLI inference must be declared remote")
	}
	if c.Screening.Default != "model" && c.Screening.Default != "keep" && c.Screening.Default != "drop" {
		return errors.New("invalid default screening action")
	}
	for _, rule := range c.Screening.Rules {
		if rule.Decision != "keep" && rule.Decision != "drop" && rule.Decision != "model" {
			return errors.New("invalid rule action")
		}
	}
	for _, n := range []int{c.Normalization.ViewBytes, c.Screening.Workers, c.Screening.MaxCalls, c.Screening.MaxRunInputBytes, c.Screening.RequestBytes, c.Screening.OutputBytes, c.Screening.Documents, c.Screening.Targets, c.Screening.Attempts, c.Screening.TimeoutSeconds, c.Delivery.MaxBytes, c.Runner.CollectFiles, c.Runner.CollectBytes, c.Runner.NormalizeRecords, c.Runner.Publications} {
		if n <= 0 {
			return errors.New("budgets must be positive")
		}
	}
	if c.Screening.Workers > 32 || c.Screening.Documents > 8 || c.Screening.Targets > 64 || c.Delivery.MaxBytes > 16<<20 {
		return errors.New("budget exceeds supported limit")
	}
	if c.Delivery.Connect != "lexical" && c.Delivery.Connect != "defer" && c.Delivery.Connect != "none" {
		return errors.New("invalid association method")
	}
	return nil
}
func (c Config) Source(id string) (Source, bool) {
	for _, s := range c.Sources {
		if s.ID == id {
			return s, true
		}
	}
	return Source{}, false
}
func (c Config) SourceIDs(enabled func(Source) bool) []string {
	var ids []string
	for _, source := range c.Sources {
		if enabled(source) {
			ids = append(ids, source.ID)
		}
	}
	return ids
}
func (c Config) Digest() string { return identity.Of(c) }
func (c Config) Canonicalized() Config {
	c.Sources = append([]Source{}, c.Sources...)
	for i := range c.Sources {
		c.Sources[i].Root = pathutil.Canonical(c.Sources[i].Root)
	}
	return c
}
func (c Config) executionDigest() string {
	c.Policy = Policy{}
	c.Sources = append([]Source{}, c.Sources...)
	for i := range c.Sources {
		c.Sources[i].RemoteCategories = nil
		c.Sources[i].Collect = false
		c.Sources[i].Normalize = false
		c.Sources[i].Screen = false
		c.Sources[i].Deliver = false
	}
	return identity.Of(c)
}
func Current(c Config) (Config, error) {
	if c.Path == "" {
		return c, nil
	}
	current, err := Load(c.Path)
	if err != nil {
		return c, err
	}
	if current.executionDigest() != c.executionDigest() {
		return c, errors.New("execution configuration changed; restart command")
	}
	return current, nil
}
