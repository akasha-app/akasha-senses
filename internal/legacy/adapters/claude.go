package adapters

import "encoding/json"

type claudeAdapter struct{ sessionAdapter }

func (claudeAdapter) Process(a *Context, s Source, object, path string, b []byte) {
	a.session(s, object, path, b, decodeClaude, true)
}
func decodeClaude(r nativeRecord, _ *sessionInfo) decodedRecord {
	if claudeMetadata[r.Type] {
		return decodedRecord{Skip: true, Omission: "metadata"}
	}
	if r.Type != "user" && r.Type != "assistant" {
		return decodedRecord{Gap: "unsupported session record"}
	}
	var m nativeMessage
	if json.Unmarshal(r.Message, &m) != nil {
		return decodedRecord{Gap: "malformed message", Fatal: true}
	}
	m.Type = "message"
	m.UserActor = "user-envelope"
	return decodedRecord{Message: m}
}

// These records are metadata or mirrors, not primary conversation evidence.
// Unknown records still produce a coverage gap; this is a versioned allowlist.
var claudeMetadata = map[string]bool{
	"progress": true, "file-history-snapshot": true, "file-history-delta": true,
	"queue-operation": true, "system": true, "custom-title": true, "ai-title": true,
	"agent-name": true, "mode": true, "permission-mode": true, "session-owner": true,
	"data-flow-records": true, "atis-latch": true, "last-prompt": true,
	"api-request-shape": true, "api-request-blob": true, "api-request": true,
	"bridge-session": true, "tools-used": true, "pr-link": true, "derived-from": true,
	"cost-state": true, "api-request-route": true, "artifact-autoreact-ledger": true,
}
