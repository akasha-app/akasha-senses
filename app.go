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
	"reflect"
	"strings"
	"syscall"
	"time"
)

type Source struct {
	ID               string   `json:"id"`
	Kind             string   `json:"kind"`
	Root             string   `json:"root"`
	Screen           bool     `json:"screen"`
	Deliver          bool     `json:"deliver"`
	RemoteCategories []string `json:"remote_categories,omitempty"`
	Scope            string   `json:"scope,omitempty"`
}
type Config struct {
	Sources          []Source `json:"sources"`
	ExcludePaths     []string `json:"exclude_paths"`
	ExcludeTools     []string `json:"exclude_tools"`
	ExcludeText      []string `json:"exclude_text"`
	Screener         []string `json:"screener"`
	Mode             string   `json:"mode"`
	AllowRemote      bool     `json:"allow_remote_synthetic"`
	Criteria         string   `json:"criteria"`
	Cortex           string   `json:"cortex"`
	TimeoutSeconds   int      `json:"timeout_seconds"`
	MaxItems         int      `json:"max_items"`
	MaxInputBytes    int      `json:"max_input_bytes"`
	MaxRunInputBytes int      `json:"max_run_input_bytes"`
	ModelIdentity    string   `json:"model_identity"`
	Connect          string   `json:"connect"`
	CollectFiles     int      `json:"collect_files"`
	CollectBytes     int      `json:"collect_bytes"`
	MaxAttempts      int      `json:"max_attempts"`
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
	Inherited     bool     `json:"inherited,omitempty"`
	Time          string   `json:"observed_at"`
}
type ObjectState struct {
	Path       string   `json:"path,omitempty"`
	Digest     string   `json:"digest"`
	Revision   int      `json:"revision"`
	Denied     bool     `json:"denied"`
	LineHashes []string `json:"line_hashes,omitempty"`
}
type Assessment struct {
	Observation    string          `json:"observation"`
	Request        json.RawMessage `json:"request"`
	Response       json.RawMessage `json:"response"`
	ID             string          `json:"id"`
	Unit           string          `json:"unit"`
	Inputs         []Passage       `json:"inputs"`
	CriteriaDigest string          `json:"criteria_digest"`
	CommandDigest  string          `json:"command_digest"`
	ModelIdentity  string          `json:"model_identity"`
	Mode           string          `json:"mode"`
	AdapterVersion string          `json:"adapter_version"`
}
type Selection struct {
	ID          string          `json:"id"`
	Observation string          `json:"observation"`
	Summary     string          `json:"summary"`
	Citations   []string        `json:"citations"`
	Batch       json.RawMessage `json:"batch,omitempty"`
	Destination string          `json:"destination,omitempty"`
	Receipt     json.RawMessage `json:"receipt,omitempty"`
	Assessment  string          `json:"assessment"`
	Unit        string          `json:"unit"`
	Connect     string          `json:"connect,omitempty"`
	Association json.RawMessage `json:"association,omitempty"`
	Held        string          `json:"held,omitempty"`
	Attempts    int             `json:"attempts,omitempty"`
	RetryAt     int64           `json:"retry_at,omitempty"`
}
type Gap struct {
	Source string `json:"source"`
	Reason string `json:"reason"`
}
type State struct {
	Version           int                    `json:"version"`
	Sources           map[string]string      `json:"sources"`
	Objects           map[string]ObjectState `json:"objects"`
	Observations      []Observation          `json:"observations"`
	Assessments       map[string]Assessment  `json:"assessments"`
	Selections        []Selection            `json:"selections"`
	Gaps              []Gap                  `json:"gaps"`
	Units             []Unit                 `json:"units"`
	UnitObservations  map[string]bool        `json:"unit_observations"`
	StoreID           string                 `json:"store_id"`
	CursorKey         string                 `json:"cursor_key"`
	Omissions         map[string]int         `json:"omissions"`
	ScanCursor        map[string]string      `json:"scan_cursor"`
	SourceOffset      int                    `json:"source_offset"`
	ScreenOffset      int                    `json:"screen_offset"`
	ScreenFresh       bool                   `json:"screen_fresh"`
	CollectionLimited map[string]bool        `json:"collection_limited"`
	AdapterCheckpoint map[string]Checkpoint  `json:"adapter_checkpoint"`
}
type App struct {
	Root       string
	Config     Config
	State      State
	db         *database
	lock       *os.File
	ConfigPath string
	Clock      func() time.Time
}

func (a *App) now() time.Time {
	if a.Clock != nil {
		return a.Clock()
	}
	return time.Now()
}
func (a *App) attemptsLimit() int {
	if a.Config.MaxAttempts > 0 {
		return a.Config.MaxAttempts
	}
	return 3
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
	if c.Mode == "" {
		c.Mode = "local"
	}
	if c.Mode != a.Config.Mode || !reflect.DeepEqual(c.Screener, a.Config.Screener) || c.Criteria != a.Config.Criteria || c.ModelIdentity != a.Config.ModelIdentity {
		return errors.New("execution configuration changed; restart command")
	}
	for _, s := range c.Sources {
		old, ok := a.source(s.ID)
		if !ok || old.Kind != s.Kind || old.Root != s.Root || old.Scope != s.Scope {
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
	if a.Config.Mode == "" {
		a.Config.Mode = "local"
	}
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
	return openApp(root, c, true)
}
func OpenReader(root string, c Config) (*App, error) { return openApp(root, c, false) }
func openApp(root string, c Config, writer bool) (*App, error) {
	if root == "" || !filepath.IsAbs(root) {
		return nil, errors.New("data root must be absolute and nonempty")
	}
	if len(c.Sources) == 0 {
		return nil, errors.New("configure at least one source")
	}
	if c.Cortex == "" {
		c.Cortex = "akasha-cortex"
	}
	if c.Mode == "" {
		c.Mode = "local"
	}
	if c.Mode != "local" && c.Mode != "remote" {
		return nil, errors.New("invalid execution mode")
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
	if c.CollectFiles < 0 || c.CollectBytes < 0 || c.MaxInputBytes < 0 || c.MaxRunInputBytes < 0 || c.MaxAttempts < 0 {
		return nil, errors.New("invalid work budget")
	}
	if c.Connect != "" && c.Connect != "lexical" && c.Connect != "none" && c.Connect != "defer" {
		return nil, errors.New("invalid association policy")
	}
	seen := map[string]bool{}
	for i, s := range c.Sources {
		if strings.TrimSpace(s.ID) == "" || strings.ContainsAny(s.ID, ":/\\ ") || seen[s.ID] || (readerFactories[s.Kind] == nil && !filepath.IsAbs(s.Root)) || (readerFactories[s.Kind] != nil && s.Scope == "") {
			return nil, errors.New("invalid source identity or root")
		}
		seen[s.ID] = true
		if s.Kind != "markdown" && s.Kind != "claude" && s.Kind != "codex" && readerFactories[s.Kind] == nil {
			return nil, errors.New("unsupported adapter")
		}
		for _, other := range c.Sources[:i] {
			if readerFactories[s.Kind] == nil && s.Kind == other.Kind && (within(canonicalPath(s.Root), canonicalPath(other.Root)) || within(canonicalPath(other.Root), canonicalPath(s.Root))) {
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
	if writer {
		if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			lock.Close()
			return nil, errors.New("store busy")
		}
	} else {
		lock.Close()
		lock = nil
	}
	db, err := openDB(filepath.Join(dir, "state.sqlite3"))
	if err != nil {
		if lock != nil {
			lock.Close()
		}
		return nil, err
	}
	os.Chmod(filepath.Join(dir, "state.sqlite3"), 0600)
	a := &App{Root: root, Config: c, db: db, lock: lock, State: State{Version: 2, Sources: map[string]string{}, Objects: map[string]ObjectState{}, Assessments: map[string]Assessment{}}}
	if err = db.load(&a.State); err != nil {
		a.Close()
		return nil, err
	}
	if a.State.Version != 2 {
		a.Close()
		return nil, errors.New("unsupported store version")
	}
	if a.State.StoreID == "" {
		var initLock *os.File
		if !writer {
			initLock, err = os.OpenFile(filepath.Join(dir, "writer.lock"), os.O_CREATE|os.O_RDWR, 0600)
			if err != nil {
				a.Close()
				return nil, err
			}
			if err = syscall.Flock(int(initLock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
				initLock.Close()
				a.Close()
				return nil, errors.New("store busy during initialization")
			}
			if err = db.load(&a.State); err != nil {
				initLock.Close()
				a.Close()
				return nil, err
			}
		}
		if a.State.StoreID == "" {
			a.State.StoreID = opaque()
			a.State.CursorKey = opaque()
			if err = a.save(); err != nil {
				if initLock != nil {
					initLock.Close()
				}
				a.Close()
				return nil, err
			}
		}
		if initLock != nil {
			initLock.Close()
		}
	}
	for _, s := range c.Sources {
		scope := s.Kind + ":" + canonicalPath(s.Root)
		if readerFactories[s.Kind] != nil {
			scope = s.Kind + ":scope:" + s.Scope
		}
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
	if within(canonicalPath(p), canonicalPath(a.Root)) {
		return true
	}
	for _, x := range a.Config.ExcludePaths {
		if within(canonicalPath(p), canonicalPath(x)) {
			return true
		}
	}
	return false
}
func (a *App) eligible(o Observation) bool {
	if a.excludedLiteral(o.Text) || a.excludedLiteral(o.GuardText) {
		return false
	}
	for _, metadata := range []string{o.NativeID, o.ParentID, o.SourceTime, o.Origin} {
		if a.excludedLiteral(metadata) {
			return false
		}
	}
	source, ok := a.source(o.Source)
	if !ok {
		return false
	}
	if (source.Kind == "claude" || source.Kind == "codex") && !o.LocationKnown && len(a.Config.ExcludePaths) > 0 {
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
				if !a.selectionAllowed(s) {
					return nil
				}
				if assessment, ok := a.State.Assessments[s.Assessment]; ok {
					var out []Observation
					seen := map[string]bool{}
					for _, id := range s.Citations {
						for _, p := range assessment.Inputs {
							if p.ID == id && !seen[p.Observation] {
								o, ok := a.observation(p.Observation)
								if ok {
									out = append(out, o)
									seen[p.Observation] = true
								}
							}
						}
					}
					return out
				}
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
		return out.Bytes(), errors.New("child command failed or timed out")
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
	var failures []error
	for i := range a.State.Selections {
		if err := a.refreshPolicy(); err != nil {
			return err
		}
		s := &a.State.Selections[i]
		if s.Receipt != nil && (s.Connect == "" || s.Association != nil) {
			continue
		}
		if s.Held != "" {
			failures = append(failures, fmt.Errorf("deliver %s: held_%s", s.ID, s.Held))
			continue
		}
		var evidence *Observation
		for j := range a.State.Observations {
			if a.State.Observations[j].ID == s.Observation {
				evidence = &a.State.Observations[j]
				break
			}
		}
		if evidence == nil || !a.selectionAllowed(*s) {
			continue
		}
		src, _ := a.source(evidence.Source)
		if !src.Deliver {
			continue
		}
		if count >= a.Config.MaxItems {
			break
		}
		if s.Attempts >= a.attemptsLimit() || s.RetryAt > a.now().Unix() {
			failures = append(failures, fmt.Errorf("deliver %s: retry_hold", s.ID))
			continue
		}
		count++
		key := "senses:" + s.ID
		if s.Batch == nil {
			s.Destination = a.Root
			s.Connect = a.Config.Connect
			if s.Connect == "" {
				s.Connect = "lexical"
			}
			sourceTime := evidence.SourceTime
			if sourceTime == "" {
				sourceTime = "unknown"
			}
			s.Batch, _ = json.Marshal(map[string]any{"key": key, "changes": []map[string]string{{"op": "add", "id": "senses:memory:" + s.ID, "source": key, "text": "Observation summary (" + evidence.Actor + ", source time " + sourceTime + "): " + s.Summary}}})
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
		argv := []string{a.Config.Cortex, "mutate"}
		if s.Connect != "" {
			argv = append(argv, "--connect", s.Connect)
		}
		s.Attempts++
		s.RetryAt = a.now().Unix() + int64(min(60, 1<<min(s.Attempts, 6)))
		if err := a.save(); err != nil {
			return err
		}
		result, err := a.command(argv, append(append([]byte{}, s.Batch...), '\n'))
		if err != nil {
			var rejection struct {
				Error string `json:"error"`
			}
			if json.Unmarshal(result, &rejection) == nil {
				switch rejection.Error {
				case "source_changed", "retired_id", "duplicate_id", "invalid_request":
					s.Held = rejection.Error
					if saveErr := a.save(); saveErr != nil {
						return saveErr
					}
					failures = append(failures, fmt.Errorf("deliver %s: held_%s", s.ID, s.Held))
					continue
				}
			}
			failures = append(failures, fmt.Errorf("deliver %s: outcome_uncertain", s.ID))
			continue
		}
		receipt, association, err := validateDelivery(result, key, s.Connect)
		if err != nil {
			failures = append(failures, fmt.Errorf("deliver %s: outcome_uncertain", s.ID))
			continue
		}
		s.Receipt = receipt
		s.Association = association
		s.RetryAt = 0
		if err = a.save(); err != nil {
			return err
		}
	}
	return errors.Join(failures...)
}
