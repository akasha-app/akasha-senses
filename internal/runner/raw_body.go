package runner

import (
	"errors"
	"github.com/akasha-app/akasha-senses/internal/identity"
	"github.com/akasha-app/akasha-senses/internal/policy"
	"strconv"
	"strings"
)

const rawBodyChunkBytes = 1 << 20

func rawBodyURI(id, digest string, offset int) string {
	return "senses://raw/" + id + "/" + digest + "/" + strconv.Itoa(offset)
}
func rawBodyReference(id, body string) map[string]any {
	digest := identity.Hash([]byte(body))
	return map[string]any{"kind": "raw-reference", "id": id, "reference": rawBodyURI(id, digest, 0), "bytes": len(body), "sha256": digest}
}
func (r *Runtime) resolveRawBody(reference string) (map[string]any, error) {
	parts := strings.Split(strings.TrimPrefix(reference, "senses://raw/"), "/")
	if len(parts) != 3 || parts[0] == "" || len(parts[1]) != 64 {
		return nil, errors.New("invalid raw body reference")
	}
	offset, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || offset < 0 {
		return nil, errors.New("invalid raw body offset")
	}
	_, body, ok := policy.ReadRawBody(r.Store, r.Config, parts[0])
	if !ok {
		return nil, errors.New("evidence unavailable")
	}
	digest := identity.Hash([]byte(body))
	if digest != parts[1] || offset >= int64(len(body)) {
		return nil, errors.New("raw body reference does not match stored evidence")
	}
	end := min(int(offset)+rawBodyChunkBytes, len(body))
	next := ""
	if end < len(body) {
		next = rawBodyURI(parts[0], digest, end)
	}
	return map[string]any{"kind": "raw-body", "id": parts[0], "offset": offset, "bytes": len(body), "sha256": digest, "encoding": "json", "data": []byte(body[int(offset):end]), "next": next}, nil
}
