package feed

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"unicode/utf8"

	"github.com/akasha-app/akasha-senses/internal/sessions"
)

const (
	Appended = "appended"
	Created  = "created"
	Updated  = "updated"
	Deleted  = "deleted"
)

type Change struct {
	Seq        int64            `json:"seq"`
	ID         string           `json:"id"`
	Source     string           `json:"source"`
	Kind       string           `json:"kind"`
	Entity     string           `json:"entity"`
	Change     string           `json:"change"`
	ObservedAt string           `json:"observed_at"`
	Location   string           `json:"location,omitempty"`
	Entries    []sessions.Entry `json:"entries,omitempty"`
	Text       *string          `json:"text,omitempty"`
	Diff       string           `json:"diff,omitempty"`
	Truncated  bool             `json:"truncated,omitempty"`
}

// newID identifies one recorded change. It is stored with the change, so a
// repeated delivery keeps it, while a later change of the same note is distinct.
func newID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// truncate cuts at a UTF-8 boundary so the result stays valid text.
func truncate(text string, limit int) (string, bool) {
	if len(text) <= limit {
		return text, false
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut], true
}
