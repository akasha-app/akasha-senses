package formats

func decodeMarkdown(data []byte) (Record, error) {
	return Record{Events: []Event{{Kind: "document", Actor: "unknown", Text: string(data), Selector: "/"}}, Complete: true}, nil
}
