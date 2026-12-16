package adapters

type codex struct{}

func (codex) Format() string   { return "codex" }
func (codex) IsDocument() bool { return false }

func (codex) Extension() string { return ".jsonl" }
func (codex) Read(source, object, path string, after Checkpoint, limit int) (Page, error) {
	return session("codex", source, object, path, after, limit)
}
