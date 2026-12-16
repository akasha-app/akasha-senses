package adapters

import (
	"bytes"
	"errors"
	"io"
	"os"
	"syscall"
	"unicode/utf8"

	"github.com/akasha-app/akasha-senses/internal/identity"
	"github.com/akasha-app/akasha-senses/internal/model"
)

type Checkpoint struct {
	Generation int    `json:"generation"`
	Offset     int64  `json:"offset"`
	Prefix     string `json:"prefix"`
	Removed    bool   `json:"removed"`
}
type Page struct {
	Records    []model.Raw
	Checkpoint Checkpoint
	Prefix     []byte
	More       bool
	Gap        string
	Bytes      int
}
type FileAdapter interface {
	Extension() string
	Format() string
	IsDocument() bool
	Read(source, object, path string, after Checkpoint, limit int) (Page, error)
}

var registry = map[string]FileAdapter{"claude": claude{}, "codex": codex{}, "markdown": markdown{}}

func Lookup(kind string) (FileAdapter, bool) { adapter, ok := registry[kind]; return adapter, ok }
func stableRead(path string) ([]byte, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	before, err := f.Stat()
	if err != nil || !before.Mode().IsRegular() || before.Size() > 16<<20 {
		return nil, errors.New("unsupported source file")
	}
	data, err := io.ReadAll(io.LimitReader(f, 16<<20+1))
	if err != nil {
		return nil, err
	}
	after, err := f.Stat()
	current, currentErr := os.Lstat(path)
	if err != nil || currentErr != nil || !os.SameFile(before, current) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) || len(data) > 16<<20 || !utf8.Valid(data) {
		return nil, errors.New("unstable or unsupported source file")
	}
	return data, nil
}
func session(kind, source, object, path string, after Checkpoint, limit int) (Page, error) {
	data, err := stableRead(path)
	if err != nil {
		return Page{}, err
	}
	page := Page{Checkpoint: after, Bytes: len(data)}
	if page.Checkpoint.Generation == 0 {
		page.Checkpoint.Generation = 1
	}
	if after.Removed || after.Offset > int64(len(data)) || after.Offset > 0 && identity.Hash(data[:after.Offset]) != after.Prefix {
		page.Checkpoint.Generation++
		page.Checkpoint.Offset = 0
		page.Gap = "session_continuity_changed"
	}
	offset := page.Checkpoint.Offset
	end := bytes.LastIndexByte(data, '\n') + 1
	if end < len(data) {
		page.Gap = "incomplete_tail"
	}
	page.Prefix = data[:end]
	for offset < int64(end) && len(page.Records) < limit {
		next := offset + int64(bytes.IndexByte(data[offset:end], '\n')) + 1
		raw := model.Raw{Source: source, Object: object, Generation: page.Checkpoint.Generation, Position: offset, End: next, Format: kind, Data: append([]byte{}, data[offset:next]...)}
		raw.ID = identity.Of([]any{source, object, raw.Generation, offset})
		page.Records = append(page.Records, raw)
		offset = next
	}
	page.More = offset < int64(end)
	page.Checkpoint.Offset = offset
	page.Checkpoint.Prefix = identity.Hash(data[:offset])
	page.Checkpoint.Removed = false
	return page, nil
}
