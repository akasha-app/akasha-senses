package main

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
