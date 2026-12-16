package storage

import (
	"errors"
	"os"
	"syscall"
)

// LockStage serializes one coordinator, without blocking readers or other stages.
func (s *Store) LockStage(stage string) (func(), error) {
	allowed := map[string]bool{"collect": true, "normalize": true, "screen": true, "export": true, "ingest": true}
	if !allowed[stage] {
		return nil, errors.New("unknown stage lock")
	}
	fd, err := os.OpenFile(s.Path+"."+stage+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(fd.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		fd.Close()
		return nil, errors.New("stage coordinator busy")
	}
	return func() { syscall.Flock(int(fd.Fd()), syscall.LOCK_UN); fd.Close() }, nil
}
