package formats

func decodeCodex(data []byte) (Record, error) { return decodeNative("codex", data) }
