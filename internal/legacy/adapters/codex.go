package adapters

import (
	"encoding/json"
	"path/filepath"
)

type codexAdapter struct{ sessionAdapter }

func (codexAdapter) Process(a *Context, s Source, object, path string, b []byte) {
	a.session(s, object, path, b, decodeCodex, false)
}
func decodeCodex(r nativeRecord, info *sessionInfo) decodedRecord {
	if r.Type == "session_meta" || r.Type == "turn_context" {
		var meta struct {
			Cwd, ID    string
			Source     json.RawMessage
			ForkedFrom string `json:"forked_from_id"`
		}
		if json.Unmarshal(r.Payload, &meta) != nil {
			return decodedRecord{Gap: "malformed metadata", Fatal: true}
		}
		if meta.Cwd != "" {
			if filepath.IsAbs(meta.Cwd) {
				info.Paths = append(info.Paths, meta.Cwd)
			} else {
				info.InvalidLocation = true
			}
		}
		if meta.ID != "" {
			info.SessionID = meta.ID
		}
		if len(meta.Source) > 0 {
			info.Origin = stringValue(meta.Source)
		}
		if meta.ForkedFrom != "" {
			info.ParentID = meta.ForkedFrom
		}
		return decodedRecord{Skip: true}
	}
	if r.Type == "event_msg" || r.Type == "world_state" || r.Type == "token_usage_record" {
		return decodedRecord{Skip: true, Omission: "mirror_or_metadata"}
	}
	if r.Type != "response_item" {
		return decodedRecord{Gap: "unsupported session record"}
	}
	var m nativeMessage
	if json.Unmarshal(r.Payload, &m) != nil {
		return decodedRecord{Gap: "malformed response item", Fatal: true}
	}
	return decodedRecord{Message: m}
}
