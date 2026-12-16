package model

import "encoding/json"

type Checkpoint string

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
