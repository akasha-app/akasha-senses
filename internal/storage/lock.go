package storage

import (
	"os"
	"syscall"
)

// LockSync makes concurrent synchronizations wait for each other, so a source
// is never compared against a baseline another process is about to replace.
func (s *Store) LockSync() (func(), error) {
	fd, err := os.OpenFile(s.Path+".sync.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(fd.Fd()), syscall.LOCK_EX); err != nil {
		fd.Close()
		return nil, err
	}
	return func() { syscall.Flock(int(fd.Fd()), syscall.LOCK_UN); fd.Close() }, nil
}
