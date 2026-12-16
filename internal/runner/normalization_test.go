package runner

import (
	"context"
	"encoding/json"
	"github.com/akasha-app/akasha-senses/internal/model"
	"os"
	"path/filepath"
	"testing"
)

func TestCompletedTurnDoesNotMarkFollowingTurnComplete(t *testing.T) {
	r, _, input, _ := fixture(t, nil)
	writeConversation(t, input)
	fd, err := os.OpenFile(filepath.Join(input, "session.jsonl"), os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	json.NewEncoder(fd).Encode(map[string]any{"type": "response_item", "payload": map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": "A new turn is still open."}}}})
	fd.Close()
	if err := r.Collect(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := r.Normalize(context.Background()); err != nil {
		t.Fatal(err)
	}
	rows, err := r.Store.Query("SELECT body FROM documents ORDER BY seq")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("native turn boundary ignored: %d views", len(rows))
	}
	var first, second model.Document
	json.Unmarshal([]byte(rows[0][0]), &first)
	json.Unmarshal([]byte(rows[1][0]), &second)
	if first.Completeness != "complete" || second.Completeness != "open" || len(second.Context) == 0 {
		t.Fatalf("incorrect completeness or missing earlier context: %+v %+v", first, second)
	}
}
