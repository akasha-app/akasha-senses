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
	if !filepath.IsAbs(root) || root == "" {
		return nil, errors.New("data root must be absolute")
	}
	if _, err := os.Stat(filepath.Join(root, "senses", "state.sqlite3")); err == nil {
		return nil, errors.New("legacy store requires explicit migration or a fresh root")
	}
	for _, path := range []string{root, filepath.Join(root, "senses")} {
		if err := os.MkdirAll(path, 0700); err != nil {
			return nil, err
		}
		st, err := os.Lstat(path)
		if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 || st.Mode().Perm()&0077 != 0 {
			return nil, errors.New("data directories must be private and not symlinks")
		}
	}
	canonical, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	root = canonical
	filename := filepath.Join(root, "senses", "v2.sqlite3")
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
	if len(rows) != 1 || rows[0][0] != "2" {
		s.Close()
		return nil, errors.New("unsupported store schema")
	}
	if err := s.initializeBodyAccounting(); err != nil {
		s.Close()
		return nil, err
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
		if C.GoString(C.sqlite3_errmsg(tx.store.handle)) == "body quota exceeded" {
			return 0, errors.New("storage body quota reached")
		}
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
	"PRAGMA journal_mode=WAL", "PRAGMA synchronous=FULL", "PRAGMA foreign_keys=ON", "PRAGMA recursive_triggers=ON",
	"CREATE TABLE IF NOT EXISTS meta(key TEXT PRIMARY KEY,value TEXT NOT NULL)",
	"INSERT OR IGNORE INTO meta VALUES('schema','2')",
	"CREATE TABLE IF NOT EXISTS sources(id TEXT PRIMARY KEY,scope TEXT NOT NULL,generation INTEGER NOT NULL DEFAULT 1)",
	"CREATE TABLE IF NOT EXISTS traversal(source TEXT NOT NULL,path TEXT NOT NULL,offset INTEGER NOT NULL DEFAULT 0,stamp TEXT NOT NULL DEFAULT '',PRIMARY KEY(source,path))",
	"CREATE TABLE IF NOT EXISTS pending_files(source TEXT NOT NULL,path TEXT NOT NULL,seen INTEGER NOT NULL,PRIMARY KEY(source,path))",
	"CREATE TABLE IF NOT EXISTS objects(source TEXT NOT NULL,path TEXT NOT NULL,checkpoint TEXT NOT NULL,seen INTEGER NOT NULL,denied INTEGER NOT NULL DEFAULT 0,PRIMARY KEY(source,path))",
	"CREATE TABLE IF NOT EXISTS raw(seq INTEGER PRIMARY KEY,id TEXT UNIQUE NOT NULL,source TEXT NOT NULL,object TEXT NOT NULL,generation INTEGER NOT NULL,position INTEGER NOT NULL,body TEXT NOT NULL,bytes INTEGER NOT NULL,normalized INTEGER NOT NULL DEFAULT 0)",
	"CREATE INDEX IF NOT EXISTS raw_pending ON raw(normalized,source,seq)",
	"CREATE INDEX IF NOT EXISTS raw_object ON raw(source,object,generation,position)",
	"CREATE TABLE IF NOT EXISTS coverage(id INTEGER PRIMARY KEY,source TEXT,object TEXT,position INTEGER,reason TEXT NOT NULL,UNIQUE(source,object,position,reason))",
	"CREATE TABLE IF NOT EXISTS barriers(source TEXT,object TEXT,generation INTEGER,position INTEGER,PRIMARY KEY(source,object,generation,position))",
	"CREATE TABLE IF NOT EXISTS blocks(seq INTEGER PRIMARY KEY,id TEXT UNIQUE NOT NULL,raw_id TEXT NOT NULL,source TEXT NOT NULL,object TEXT NOT NULL,generation INTEGER NOT NULL,boundary INTEGER NOT NULL,call_id TEXT,body TEXT NOT NULL)",
	"CREATE INDEX IF NOT EXISTS blocks_context ON blocks(source,object,generation,boundary,seq)",
	"CREATE INDEX IF NOT EXISTS blocks_call ON blocks(source,object,call_id)",
	"CREATE TABLE IF NOT EXISTS documents(seq INTEGER PRIMARY KEY,id TEXT UNIQUE NOT NULL,source TEXT NOT NULL,object TEXT NOT NULL,body TEXT NOT NULL,state TEXT NOT NULL DEFAULT 'pending',attempts INTEGER NOT NULL DEFAULT 0,retry_at INTEGER NOT NULL DEFAULT 0,lease TEXT,lease_until INTEGER NOT NULL DEFAULT 0,failure TEXT,assessment TEXT,epoch TEXT)",
	"CREATE INDEX IF NOT EXISTS documents_pending ON documents(state,retry_at,source,seq)",
	"CREATE TABLE IF NOT EXISTS assessments(id TEXT PRIMARY KEY,document TEXT NOT NULL,body TEXT NOT NULL)",
	"CREATE TABLE IF NOT EXISTS requests(id TEXT PRIMARY KEY,body TEXT NOT NULL)",
	"CREATE TABLE IF NOT EXISTS decisions(target TEXT PRIMARY KEY,document TEXT NOT NULL,decision TEXT NOT NULL,support TEXT NOT NULL,assessment TEXT NOT NULL,exported INTEGER NOT NULL DEFAULT 0)",
	"CREATE INDEX IF NOT EXISTS decisions_export ON decisions(exported,decision,document)",
	"CREATE TABLE IF NOT EXISTS publications(id TEXT PRIMARY KEY,source TEXT NOT NULL,body TEXT NOT NULL,state TEXT NOT NULL,bytes INTEGER NOT NULL)",
	"CREATE INDEX IF NOT EXISTS publications_pending ON publications(state,id)",
	"CREATE INDEX IF NOT EXISTS publications_dispatch ON publications(state,source,id)",
	"CREATE TABLE IF NOT EXISTS delivery_attempts(publication TEXT PRIMARY KEY REFERENCES publications(id) ON DELETE CASCADE,attempts INTEGER NOT NULL)",
	"CREATE INDEX IF NOT EXISTS delivery_attempts_count ON delivery_attempts(attempts,publication)",
	"CREATE TRIGGER IF NOT EXISTS publications_attempts_insert AFTER INSERT ON publications BEGIN INSERT INTO delivery_attempts VALUES(NEW.id,COALESCE(json_extract(NEW.body,'$.attempts'),0)); END",
	"CREATE TRIGGER IF NOT EXISTS publications_attempts_update AFTER UPDATE OF body ON publications BEGIN INSERT INTO delivery_attempts VALUES(NEW.id,COALESCE(json_extract(NEW.body,'$.attempts'),0)) ON CONFLICT(publication) DO UPDATE SET attempts=excluded.attempts; END",
	"INSERT OR IGNORE INTO delivery_attempts SELECT id,COALESCE(json_extract(body,'$.attempts'),0) FROM publications WHERE NOT EXISTS(SELECT 1 FROM delivery_attempts WHERE publication=publications.id)",
	"CREATE TABLE IF NOT EXISTS admissions(raw_id TEXT NOT NULL,selector TEXT NOT NULL,start INTEGER NOT NULL,end INTEGER NOT NULL,destination TEXT NOT NULL,publication TEXT NOT NULL,state TEXT NOT NULL,PRIMARY KEY(raw_id,selector,start,end,destination))",
	"CREATE TABLE IF NOT EXISTS cache(key TEXT PRIMARY KEY,body TEXT NOT NULL)",
}
