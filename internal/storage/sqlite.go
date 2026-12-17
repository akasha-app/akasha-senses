package storage

/*
#cgo LDFLAGS: -lsqlite3
#include <sqlite3.h>
#include <stdlib.h>
static int bind_string(sqlite3_stmt *s, int index, const char *value, int size) {
 return sqlite3_bind_text(s, index, value, size, SQLITE_TRANSIENT);
}
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"unsafe"
)

type Row []string
type Store struct {
	mu     sync.Mutex
	handle *C.sqlite3
	Path   string
}
type Tx struct{ store *Store }

func Open(root string) (*Store, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("data root must be absolute")
	}
	if err := os.MkdirAll(filepath.Join(root, "senses"), 0700); err != nil {
		return nil, err
	}
	st, err := os.Lstat(filepath.Join(root, "senses"))
	if err != nil || !st.IsDir() || st.Mode().Perm()&0077 != 0 {
		return nil, errors.New("senses directory must be private")
	}
	canonical, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	root = canonical
	filename := filepath.Join(root, "senses", "senses.sqlite3")
	if info, err := os.Lstat(filename); err == nil && (!info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0) {
		return nil, errors.New("invalid database file")
	}
	s := &Store{Path: filename}
	p := C.CString(s.Path)
	defer C.free(unsafe.Pointer(p))
	if C.sqlite3_open_v2(p, &s.handle, C.SQLITE_OPEN_READWRITE|C.SQLITE_OPEN_CREATE|C.SQLITE_OPEN_FULLMUTEX, nil) != C.SQLITE_OK {
		s.Close()
		return nil, errors.New("cannot open database")
	}
	C.sqlite3_busy_timeout(s.handle, 5000)
	os.Chmod(s.Path, 0600)
	for _, sql := range schema {
		if _, err := s.Exec(sql); err != nil {
			s.Close()
			return nil, err
		}
	}
	rows, err := s.Query("SELECT value FROM meta WHERE key='schema'")
	if err != nil {
		s.Close()
		return nil, err
	}
	if len(rows) != 1 || rows[0][0] != "1" {
		s.Close()
		return nil, errors.New("unsupported store schema")
	}
	return s, nil
}
func (s *Store) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.handle != nil {
		C.sqlite3_close_v2(s.handle)
		s.handle = nil
	}
}
func (s *Store) Exec(sql string, args ...any) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return (&Tx{s}).Exec(sql, args...)
}
func (s *Store) Query(sql string, args ...any) ([]Row, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return (&Tx{s}).Query(sql, args...)
}
func (s *Store) Transaction(fn func(*Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx := &Tx{s}
	if _, err := tx.Exec("BEGIN IMMEDIATE"); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Exec("ROLLBACK")
		return err
	}
	_, err := tx.Exec("COMMIT")
	if err != nil {
		tx.Exec("ROLLBACK")
	}
	return err
}
func (tx *Tx) prepare(sql string, args []any) (*C.sqlite3_stmt, error) {
	if tx.store.handle == nil {
		return nil, errors.New("store closed")
	}
	query := C.CString(sql)
	defer C.free(unsafe.Pointer(query))
	var statement *C.sqlite3_stmt
	if C.sqlite3_prepare_v2(tx.store.handle, query, -1, &statement, nil) != C.SQLITE_OK {
		return nil, errors.New("database prepare failed")
	}
	for i, arg := range args {
		var status C.int
		switch value := arg.(type) {
		case int:
			status = C.sqlite3_bind_int64(statement, C.int(i+1), C.sqlite3_int64(value))
		case int64:
			status = C.sqlite3_bind_int64(statement, C.int(i+1), C.sqlite3_int64(value))
		case nil:
			status = C.sqlite3_bind_null(statement, C.int(i+1))
		default:
			text := fmt.Sprint(value)
			p := C.CString(text)
			status = C.bind_string(statement, C.int(i+1), p, C.int(len(text)))
			C.free(unsafe.Pointer(p))
		}
		if status != C.SQLITE_OK {
			C.sqlite3_finalize(statement)
			return nil, errors.New("database bind failed")
		}
	}
	return statement, nil
}
func (tx *Tx) Exec(sql string, args ...any) (int64, error) {
	st, err := tx.prepare(sql, args)
	if err != nil {
		return 0, err
	}
	defer C.sqlite3_finalize(st)
	result := C.sqlite3_step(st)
	if result != C.SQLITE_DONE && result != C.SQLITE_ROW {
		return 0, errors.New("database operation failed")
	}
	return int64(C.sqlite3_changes(tx.store.handle)), nil
}
func (tx *Tx) Query(sql string, args ...any) ([]Row, error) {
	st, err := tx.prepare(sql, args)
	if err != nil {
		return nil, err
	}
	defer C.sqlite3_finalize(st)
	var rows []Row
	for {
		result := C.sqlite3_step(st)
		if result == C.SQLITE_DONE {
			return rows, nil
		}
		if result != C.SQLITE_ROW {
			return nil, errors.New("database read failed")
		}
		row := make(Row, int(C.sqlite3_column_count(st)))
		for i := range row {
			p := C.sqlite3_column_text(st, C.int(i))
			if p != nil {
				row[i] = C.GoStringN((*C.char)(unsafe.Pointer(p)), C.sqlite3_column_bytes(st, C.int(i)))
			}
		}
		rows = append(rows, row)
	}
}

var schema = []string{
	"PRAGMA journal_mode=WAL", "PRAGMA synchronous=FULL",
	"CREATE TABLE IF NOT EXISTS meta(key TEXT PRIMARY KEY,value TEXT NOT NULL)",
	"INSERT OR IGNORE INTO meta VALUES('schema','1')",
	"INSERT OR IGNORE INTO meta VALUES('expired_through','0')",
	"CREATE TABLE IF NOT EXISTS sources(id TEXT PRIMARY KEY,scope TEXT NOT NULL,last_run INTEGER NOT NULL DEFAULT 0,last_error TEXT NOT NULL DEFAULT '')",
	"CREATE TABLE IF NOT EXISTS streams(source TEXT NOT NULL,entity TEXT NOT NULL,offset INTEGER NOT NULL,head TEXT NOT NULL,state TEXT NOT NULL,PRIMARY KEY(source,entity))",
	"CREATE TABLE IF NOT EXISTS snapshots(source TEXT NOT NULL,entity TEXT NOT NULL,hash TEXT NOT NULL,body TEXT,PRIMARY KEY(source,entity))",
	"CREATE TABLE IF NOT EXISTS changes(seq INTEGER PRIMARY KEY AUTOINCREMENT,id TEXT UNIQUE NOT NULL,source TEXT NOT NULL,observed INTEGER NOT NULL,root TEXT NOT NULL,real TEXT NOT NULL,rules TEXT NOT NULL,body TEXT NOT NULL)",
	"CREATE INDEX IF NOT EXISTS changes_observed ON changes(observed)",
	"CREATE TABLE IF NOT EXISTS consumers(name TEXT PRIMARY KEY,acked INTEGER NOT NULL)",
}
