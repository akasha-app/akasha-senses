package main

/*
#cgo LDFLAGS: -lsqlite3
#include <sqlite3.h>
#include <stdlib.h>
static int bind_text(sqlite3_stmt *s, const char *v, int n) {
    return sqlite3_bind_text(s, 1, v, n, SQLITE_TRANSIENT);
}
*/
import "C"

import (
	"encoding/json"
	"errors"
	"unsafe"
)

// The experiment stores one atomic state document. Indexed tables are deferred.
type database struct{ handle *C.sqlite3 }

func openDB(path string) (*database, error) {
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	d := &database{}
	if C.sqlite3_open(p, &d.handle) != C.SQLITE_OK {
		d.close()
		return nil, errors.New("cannot open state database")
	}
	if err := d.exec("PRAGMA journal_mode=WAL; PRAGMA synchronous=FULL; CREATE TABLE IF NOT EXISTS state (id INTEGER PRIMARY KEY CHECK(id=1), body TEXT NOT NULL)"); err != nil {
		d.close()
		return nil, err
	}
	return d, nil
}

func (d *database) exec(sql string) error {
	s := C.CString(sql)
	defer C.free(unsafe.Pointer(s))
	if C.sqlite3_exec(d.handle, s, nil, nil, nil) != C.SQLITE_OK {
		return errors.New("state database operation failed")
	}
	return nil
}
func (d *database) statement(sql string) (*C.sqlite3_stmt, error) {
	s := C.CString(sql)
	defer C.free(unsafe.Pointer(s))
	var st *C.sqlite3_stmt
	if C.sqlite3_prepare_v2(d.handle, s, -1, &st, nil) != C.SQLITE_OK {
		return nil, errors.New("state database prepare failed")
	}
	return st, nil
}
func (d *database) load(state *State) error {
	s, err := d.statement("SELECT body FROM state WHERE id=1")
	if err != nil {
		return err
	}
	defer C.sqlite3_finalize(s)
	switch C.sqlite3_step(s) {
	case C.SQLITE_ROW:
		b := C.GoBytes(unsafe.Pointer(C.sqlite3_column_text(s, 0)), C.sqlite3_column_bytes(s, 0))
		return json.Unmarshal(b, state)
	case C.SQLITE_DONE:
		return nil
	default:
		return errors.New("state database read failed")
	}
}
func (d *database) save(state *State) error {
	b, err := json.Marshal(state)
	if err != nil {
		return err
	}
	s, err := d.statement("INSERT INTO state(id,body) VALUES(1,?) ON CONFLICT(id) DO UPDATE SET body=excluded.body")
	if err != nil {
		return err
	}
	defer C.sqlite3_finalize(s)
	p := C.CString(string(b))
	defer C.free(unsafe.Pointer(p))
	if C.bind_text(s, p, C.int(len(b))) != C.SQLITE_OK || C.sqlite3_step(s) != C.SQLITE_DONE {
		return errors.New("state database commit failed")
	}
	return nil
}
func (d *database) close() {
	if d.handle != nil {
		C.sqlite3_close(d.handle)
		d.handle = nil
	}
}
