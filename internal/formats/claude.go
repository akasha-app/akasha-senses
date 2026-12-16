package formats

func decodeClaude(data []byte) (Record, error) { return decodeNative("claude", data) }
