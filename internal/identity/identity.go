package identity

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

func Hash(data []byte) string { digest := sha256.Sum256(data); return hex.EncodeToString(digest[:]) }
func Of(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return Hash(data)
}
func New() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(value[:])
}
