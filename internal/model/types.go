package model

import "encoding/json"

type Raw struct {
	ID            string   `json:"id"`
	Source        string   `json:"source"`
	Object        string   `json:"object"`
	Generation    int      `json:"generation"`
	Position      int64    `json:"position"`
	End           int64    `json:"end"`
	Format        string   `json:"format"`
	Data          []byte   `json:"data"`
	Paths         []string `json:"paths"`
	Observed      string   `json:"observed"`
	SourceTime    string   `json:"source_time,omitempty"`
	Removed       bool     `json:"removed,omitempty"`
	Document      bool     `json:"document"`
	Boundary      int64    `json:"boundary"`
	Tools         []string `json:"tools,omitempty"`
	Guard         string   `json:"guard,omitempty"`
	Guards        []string `json:"guards,omitempty"`
	LocationKnown bool     `json:"location_known"`
}

type Block struct {
	Version    string   `json:"normalizer_version"`
	ID         string   `json:"id"`
	RawID      string   `json:"raw_id"`
	Source     string   `json:"source"`
	Object     string   `json:"object"`
	Generation int      `json:"generation"`
	Boundary   int64    `json:"boundary"`
	Selector   string   `json:"selector"`
	Ordinal    int      `json:"ordinal"`
	Start      int      `json:"start"`
	End        int      `json:"end"`
	Kind       string   `json:"kind"`
	Actor      string   `json:"actor"`
	Text       string   `json:"text"`
	CallID     string   `json:"call_id,omitempty"`
	ParentID   string   `json:"parent_id,omitempty"`
	NativeID   string   `json:"native_id,omitempty"`
	Tool       string   `json:"tool,omitempty"`
	SourceTime string   `json:"source_time,omitempty"`
	Observed   string   `json:"observed"`
	Required   []string `json:"required,omitempty"`
	Missing    bool     `json:"missing,omitempty"`
}

type Document struct {
	ID           string   `json:"id"`
	Source       string   `json:"source"`
	Object       string   `json:"object"`
	Targets      []string `json:"targets"`
	Context      []string `json:"context"`
	Prior        []string `json:"prior,omitempty"`
	Completeness string   `json:"completeness"`
	InputDigest  string   `json:"input_digest"`
}

type InputBlock struct {
	ID         string   `json:"id"`
	Role       string   `json:"role"`
	Kind       string   `json:"kind"`
	Actor      string   `json:"actor"`
	Text       string   `json:"text"`
	SourceTime string   `json:"source_time,omitempty"`
	Observed   string   `json:"observed,omitempty"`
	Tool       string   `json:"tool,omitempty"`
	CallID     string   `json:"call_id,omitempty"`
	NativeID   string   `json:"native_id,omitempty"`
	ParentID   string   `json:"parent_id,omitempty"`
	Required   []string `json:"required,omitempty"`
	Missing    bool     `json:"missing,omitempty"`
}
type InputDocument struct {
	Completeness string       `json:"completeness"`
	ID           string       `json:"id"`
	Targets      []string     `json:"targets"`
	Blocks       []InputBlock `json:"blocks"`
}
type Request struct {
	Version      int             `json:"version"`
	Instructions string          `json:"instructions"`
	Criterion    string          `json:"criterion"`
	Documents    []InputDocument `json:"documents"`
}
type Decision struct {
	Target   string   `json:"target"`
	Decision string   `json:"decision"`
	Support  []string `json:"support"`
	Reason   string   `json:"reason"`
}
type DocumentResult struct {
	ID        string     `json:"id"`
	Decisions []Decision `json:"decisions"`
}
type Response struct {
	Version   int              `json:"version"`
	Documents []DocumentResult `json:"documents"`
}
type Assessment struct {
	Method         string          `json:"method"`
	RequestID      string          `json:"request_id"`
	Provider       string          `json:"provider"`
	Model          string          `json:"model"`
	Effort         string          `json:"reasoning_effort"`
	AcceptedPolicy string          `json:"accepted_policy"`
	ID             string          `json:"id"`
	Document       string          `json:"document"`
	Policy         string          `json:"policy"`
	Request        Request         `json:"-"`
	Result         DocumentResult  `json:"result"`
	Usage          json.RawMessage `json:"usage,omitempty"`
}
type Publication struct {
	ID           string          `json:"id"`
	Path         string          `json:"path"`
	Digest       string          `json:"digest"`
	Source       string          `json:"source"`
	Targets      []string        `json:"targets"`
	Support      []string        `json:"support"`
	Dependencies []string        `json:"dependencies"`
	Assessments  []string        `json:"assessments"`
	Prior        []string        `json:"prior,omitempty"`
	Destination  string          `json:"destination"`
	BinaryDigest string          `json:"binary_digest"`
	Connect      string          `json:"connect"`
	Batch        []byte          `json:"batch,omitempty"`
	Key          string          `json:"key,omitempty"`
	Receipt      json.RawMessage `json:"receipt,omitempty"`
	Association  json.RawMessage `json:"association,omitempty"`
	State        string          `json:"state"`
	Attempts     int             `json:"attempts"`
	Failure      string          `json:"failure,omitempty"`
}
