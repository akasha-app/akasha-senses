package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type Source struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Root    string `json:"root"`
	Screen  bool   `json:"screen"`
	Deliver bool   `json:"deliver"`
}
type Config struct {
	Sources        []Source `json:"sources"`
	ExcludePaths   []string `json:"exclude_paths"`
	ExcludeTools   []string `json:"exclude_tools"`
	ExcludeText    []string `json:"exclude_text"`
	Screener       []string `json:"screener"`
	Mode           string   `json:"mode"`
	AllowRemote    bool     `json:"allow_remote_synthetic"`
	Criteria       string   `json:"criteria"`
	Cortex         string   `json:"cortex"`
	TimeoutSeconds int      `json:"timeout_seconds"`
	MaxItems       int      `json:"max_items"`
}
type Observation struct {
	ID            string   `json:"id"`
	Source        string   `json:"source"`
	Object        string   `json:"object"`
	Revision      int      `json:"revision"`
	Kind          string   `json:"kind"`
	Actor         string   `json:"actor"`
	Text          string   `json:"text"`
	Paths         []string `json:"paths"`
	CallID        string   `json:"call_id,omitempty"`
	Tool          string   `json:"tool,omitempty"`
	GuardText     string   `json:"guard_text,omitempty"`
	LocationKnown bool     `json:"location_known"`
	NativeID      string   `json:"native_id,omitempty"`
	ParentID      string   `json:"parent_id,omitempty"`
	SourceTime    string   `json:"source_time,omitempty"`
	Origin        string   `json:"origin,omitempty"`
	Position      string   `json:"position,omitempty"`
	Time          string   `json:"observed_at"`
}
type ObjectState struct {
	Digest   string `json:"digest"`
	Revision int    `json:"revision"`
	Denied   bool   `json:"denied"`
}
type Assessment struct {
	Observation string          `json:"observation"`
	Request     json.RawMessage `json:"request"`
	Response    json.RawMessage `json:"response"`
}
type Selection struct {
	ID          string          `json:"id"`
	Observation string          `json:"observation"`
	Summary     string          `json:"summary"`
	Citations   []string        `json:"citations"`
	Batch       json.RawMessage `json:"batch,omitempty"`
	Destination string          `json:"destination,omitempty"`
	Receipt     json.RawMessage `json:"receipt,omitempty"`
}
type Gap struct {
	Source string `json:"source"`
	Reason string `json:"reason"`
}
type State struct {
	Version      int                    `json:"version"`
	Sources      map[string]string      `json:"sources"`
	Objects      map[string]ObjectState `json:"objects"`
	Observations []Observation          `json:"observations"`
	Assessments  map[string]Assessment  `json:"assessments"`
	Selections   []Selection            `json:"selections"`
	Gaps         []Gap                  `json:"gaps"`
}
type App struct {
	Root       string
	Config     Config
	State      State
	db         *database
	lock       *os.File
	ConfigPath string
}

func (a *App) refreshPolicy() error {
	if a.ConfigPath == "" {
		return nil
	}
	b, err := os.ReadFile(a.ConfigPath)
	if err != nil {
		return errors.New("policy unavailable")
	}
	var c Config
	if strictJSON(b, &c) != nil {
		return errors.New("policy invalid")
	}
	for _, s := range c.Sources {
		old, ok := a.source(s.ID)
		if !ok || old.Kind != s.Kind || old.Root != s.Root {
			return errors.New("source scope changed during run")
		}
	}
	for _, p := range c.ExcludePaths {
		if !filepath.IsAbs(p) {
			return errors.New("policy invalid")
		}
	}
	a.Config.ExcludePaths = c.ExcludePaths
	a.Config.ExcludeText = c.ExcludeText
	a.Config.ExcludeTools = c.ExcludeTools
	a.Config.Sources = c.Sources
	a.Config.Mode = c.Mode
	a.Config.AllowRemote = c.AllowRemote
	return nil
}

func opaque() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func within(path, root string) bool {
	r, err := filepath.Rel(root, path)
	return err == nil && (r == "." || r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)))
}
func privateDir(path string) error {
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	entry, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !entry.IsDir() || entry.Mode()&os.ModeSymlink != 0 {
		return errors.New("data directory must not be a symlink")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	// macOS exposes /tmp through /private/tmp. Resolve ancestors consistently.
	info, err := os.Stat(resolved)
	if err != nil {
		return err
	}
	if info.Mode().Perm()&0077 != 0 {
		return errors.New("data directory must be private")
	}
	return nil
}
func Open(root string, c Config) (*App, error) {
	if root == "" || !filepath.IsAbs(root) {
		return nil, errors.New("data root must be absolute and nonempty")
	}
	if len(c.Sources) == 0 {
		return nil, errors.New("configure at least one source")
	}
	if c.Cortex == "" {
		c.Cortex = "akasha-cortex"
	}
	if c.TimeoutSeconds == 0 {
		c.TimeoutSeconds = 30
	}
	if c.TimeoutSeconds < 1 {
		return nil, errors.New("invalid timeout")
	}
	if c.MaxItems == 0 {
		c.MaxItems = 100
	}
	if c.MaxItems < 1 {
		return nil, errors.New("invalid item budget")
	}
	seen := map[string]bool{}
	for i, s := range c.Sources {
		if s.ID == "" || seen[s.ID] || !filepath.IsAbs(s.Root) {
			return nil, errors.New("invalid source identity or root")
		}
		seen[s.ID] = true
		if s.Kind != "markdown" && s.Kind != "claude" && s.Kind != "codex" {
			return nil, errors.New("unsupported adapter")
		}
		for _, other := range c.Sources[:i] {
			if s.Kind == other.Kind && (within(s.Root, other.Root) || within(other.Root, s.Root)) {
				return nil, errors.New("overlapping source roots")
			}
		}
	}
	for _, p := range c.ExcludePaths {
		if !filepath.IsAbs(p) {
			return nil, errors.New("exclusion paths must be absolute")
		}
	}
	if err := privateDir(root); err != nil {
		return nil, err
	}
	dir := filepath.Join(root, "senses")
	if err := privateDir(dir); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(dir, "writer.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, errors.New("store busy")
	}
	db, err := openDB(filepath.Join(dir, "state.sqlite3"))
	if err != nil {
		lock.Close()
		return nil, err
	}
	os.Chmod(filepath.Join(dir, "state.sqlite3"), 0600)
	a := &App{Root: root, Config: c, db: db, lock: lock, State: State{Version: 1, Sources: map[string]string{}, Objects: map[string]ObjectState{}, Assessments: map[string]Assessment{}}}
	if err = db.load(&a.State); err != nil {
		a.Close()
		return nil, err
	}
	if a.State.Version != 1 {
		a.Close()
		return nil, errors.New("unsupported store version")
	}
	for _, s := range c.Sources {
		scope := s.Kind + ":" + filepath.Clean(s.Root)
		if old, ok := a.State.Sources[s.ID]; ok && old != scope {
			a.Close()
			return nil, errors.New("source scope changed")
		}
		a.State.Sources[s.ID] = scope
	}
	return a, nil
}
func (a *App) Close() {
	if a.db != nil {
		a.db.close()
		a.db = nil
	}
	if a.lock != nil {
		a.lock.Close()
		a.lock = nil
	}
}
func (a *App) save() error { return a.db.save(&a.State) }
func (a *App) source(id string) (Source, bool) {
	for _, s := range a.Config.Sources {
		if s.ID == id {
			return s, true
		}
	}
	return Source{}, false
}
func (a *App) pathDenied(p string) bool {
	if within(p, a.Root) {
		return true
	}
	for _, x := range a.Config.ExcludePaths {
		if within(p, x) {
			return true
		}
	}
	return false
}
func (a *App) eligible(o Observation) bool {
	source, ok := a.source(o.Source)
	if !ok {
		return false
	}
	if source.Kind != "markdown" && !o.LocationKnown && len(a.Config.ExcludePaths) > 0 {
		return false
	}
	if a.State.Objects[o.Object].Denied {
		return false
	}
	for _, p := range o.Paths {
		if a.pathDenied(p) {
			return false
		}
	}
	for _, text := range a.Config.ExcludeText {
		if text != "" && (strings.Contains(o.Text, text) || strings.Contains(o.GuardText, text)) {
			return false
		}
	}
	for _, tool := range a.Config.ExcludeTools {
		if o.Tool == tool {
			return false
		}
	}
	return true
}
func (a *App) Read(source string) []Observation {
	var out []Observation
	if source != "" {
		for _, s := range a.State.Selections {
			if "senses:"+s.ID == source {
				for _, o := range a.State.Observations {
					if o.ID == s.Observation && a.eligible(o) {
						return []Observation{o}
					}
				}
			}
		}
		return out
	}
	for _, o := range a.State.Observations {
		if a.eligible(o) {
			out = append(out, o)
		}
	}
	return out
}
func (a *App) appendObservation(o Observation) {
	o.ID = opaque()
	o.Time = time.Now().UTC().Format(time.RFC3339Nano)
	a.State.Observations = append(a.State.Observations, o)
}

type boundedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.limit {
		return 0, errors.New("output limit exceeded")
	}
	return b.Buffer.Write(p)
}
func (a *App) command(argv []string, input []byte) ([]byte, error) {
	if len(argv) == 0 {
		return nil, errors.New("command not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(a.Config.TimeoutSeconds)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return os.ErrProcessDone
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.Stdin = bytes.NewReader(input)
	cmd.Env = append(os.Environ(), "AKASHA_DATA="+a.Root)
	out := &boundedBuffer{limit: 1 << 20}
	cmd.Stdout = out
	cmd.Stderr = io.Discard
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		return nil, errors.New("child command failed or timed out")
	}
	return out.Bytes(), nil
}

// Strict decoding also rejects duplicate keys, which encoding/json otherwise accepts.
func uniqueKeys(d *json.Decoder) error {
	token, err := d.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		keys := map[string]bool{}
		for d.More() {
			k, err := d.Token()
			if err != nil {
				return err
			}
			key, ok := k.(string)
			if !ok || keys[key] {
				return errors.New("duplicate JSON key")
			}
			keys[key] = true
			if err = uniqueKeys(d); err != nil {
				return err
			}
		}
	case '[':
		for d.More() {
			if err = uniqueKeys(d); err != nil {
				return err
			}
		}
	default:
		return errors.New("invalid JSON")
	}
	_, err = d.Token()
	return err
}
func strictJSON(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	if err := uniqueKeys(d); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("extra JSON output")
	}
	d = json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	return d.Decode(v)
}

type ModelSelection struct {
	Summary   string   `json:"summary"`
	Citations []string `json:"citations"`
}
type ModelResponse struct {
	Version    int               `json:"version"`
	Selections *[]ModelSelection `json:"selections"`
}

func validateResponse(b []byte, id string) ([]ModelSelection, error) {
	var r ModelResponse
	if err := strictJSON(b, &r); err != nil {
		return nil, err
	}
	if r.Version != 1 || r.Selections == nil || len(*r.Selections) > 16 {
		return nil, errors.New("invalid model response")
	}
	for _, s := range *r.Selections {
		if strings.TrimSpace(s.Summary) == "" || len(s.Summary) > 8192 || len(s.Citations) != 1 || s.Citations[0] != id {
			return nil, errors.New("invalid selection or citation")
		}
	}
	return *r.Selections, nil
}
func (a *App) Screen() error {
	if err := a.refreshPolicy(); err != nil {
		return err
	}
	if a.Config.Mode != "local" && !(a.Config.Mode == "remote" && a.Config.AllowRemote) {
		return errors.New("screening mode not authorized")
	}
	count := 0
	for _, o := range a.State.Observations {
		if err := a.refreshPolicy(); err != nil {
			return err
		}
		if a.Config.Mode != "local" && !(a.Config.Mode == "remote" && a.Config.AllowRemote) {
			return errors.New("screening mode not authorized")
		}
		s, _ := a.source(o.Source)
		if !s.Screen || !a.eligible(o) {
			continue
		}
		if _, ok := a.State.Assessments[o.ID]; ok {
			continue
		}
		if count >= a.Config.MaxItems {
			break
		}
		count++
		request, _ := json.Marshal(map[string]any{"version": 1, "criteria": a.Config.Criteria, "passages": []map[string]string{{"id": o.ID, "role": "target", "kind": o.Kind, "actor": o.Actor, "text": o.Text}}})
		if len(request) > 128<<10 {
			return fmt.Errorf("screen %s: input limit exceeded", o.ID)
		}
		result, err := a.command(a.Config.Screener, request)
		if err != nil {
			return fmt.Errorf("screen %s: %w", o.ID, err)
		}
		selections, err := validateResponse(result, o.ID)
		if err != nil {
			return fmt.Errorf("screen %s: invalid response", o.ID)
		}
		if err := a.refreshPolicy(); err != nil {
			return err
		}
		current, _ := a.source(o.Source)
		if !current.Screen || !a.eligible(o) {
			continue
		}
		a.State.Assessments[o.ID] = Assessment{Observation: o.ID, Request: request, Response: result}
		for _, selection := range selections {
			a.State.Selections = append(a.State.Selections, Selection{ID: opaque(), Observation: o.ID, Summary: selection.Summary, Citations: selection.Citations})
		}
		if err = a.save(); err != nil {
			return err
		}
	}
	return nil
}
func validateReceipt(b []byte, key string) (json.RawMessage, error) {
	var r struct {
		Key     string  `json:"key"`
		Version *uint64 `json:"version"`
		Applied *bool   `json:"applied"`
	}
	if err := strictJSON(b, &r); err != nil {
		return nil, err
	}
	if r.Key != key || r.Version == nil || r.Applied == nil {
		return nil, errors.New("invalid receipt")
	}
	return json.RawMessage(bytes.TrimSpace(b)), nil
}
func (a *App) Deliver() error {
	count := 0
	for i := range a.State.Selections {
		if err := a.refreshPolicy(); err != nil {
			return err
		}
		s := &a.State.Selections[i]
		if s.Receipt != nil {
			continue
		}
		var evidence *Observation
		for j := range a.State.Observations {
			if a.State.Observations[j].ID == s.Observation {
				evidence = &a.State.Observations[j]
				break
			}
		}
		if evidence == nil || !a.eligible(*evidence) {
			continue
		}
		src, _ := a.source(evidence.Source)
		if !src.Deliver {
			continue
		}
		if count >= a.Config.MaxItems {
			break
		}
		count++
		key := "senses:" + s.ID
		if s.Batch == nil {
			s.Destination = a.Root
			s.Batch, _ = json.Marshal(map[string]any{"key": key, "changes": []map[string]string{{"op": "add", "id": "senses:memory:" + s.ID, "source": key, "text": "Observation summary (" + evidence.Actor + ", source time unknown): " + s.Summary}}})
			if err := a.save(); err != nil {
				return err
			}
		}
		if s.Destination != a.Root {
			return errors.New("delivery destination changed")
		}
		if len(s.Batch) > 16<<20 {
			return errors.New("delivery input limit exceeded")
		}
		result, err := a.command([]string{a.Config.Cortex, "mutate"}, append(append([]byte{}, s.Batch...), '\n'))
		if err != nil {
			return fmt.Errorf("deliver %s: outcome uncertain", s.ID)
		}
		receipt, err := validateReceipt(result, key)
		if err != nil {
			return fmt.Errorf("deliver %s: outcome uncertain", s.ID)
		}
		s.Receipt = receipt
		if err = a.save(); err != nil {
			return err
		}
	}
	return nil
}
