package adapters

type claude struct{}

func (claude) Format() string   { return "claude" }
func (claude) IsDocument() bool { return false }

func (claude) Extension() string { return ".jsonl" }
func (claude) Read(source, object, path string, after Checkpoint, limit int) (Page, error) {
	return session("claude", source, object, path, after, limit)
}
