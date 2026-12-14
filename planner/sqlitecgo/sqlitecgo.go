//go:build cgo

// Package sqlitecgo is a tiny database/sql driver on top of the system libsqlite3 (cgo).
// It exists so the project can be built and tested where no module download is possible.
// The default build uses the pure-Go modernc.org/sqlite driver instead.
package sqlitecgo

/*
#cgo LDFLAGS: -lsqlite3
#include <sqlite3.h>
#include <stdlib.h>

static int bind_text(sqlite3_stmt* s, int i, const char* v, int n) { return sqlite3_bind_text(s, i, v, n, SQLITE_TRANSIENT); }
static int bind_blob(sqlite3_stmt* s, int i, const void* v, int n) { return sqlite3_bind_blob(s, i, v, n, SQLITE_TRANSIENT); }
*/
import "C"

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"unsafe"
)

func init() { sql.Register("sqlitecgo", &Driver{}) }

type Driver struct{}

type conn struct{ db *C.sqlite3 }

func (d *Driver) Open(dsn string) (driver.Conn, error) {
	path := dsn
	var pragmas []string
	if i := strings.IndexByte(dsn, '?'); i >= 0 {
		path = dsn[:i]
		if q, err := url.ParseQuery(dsn[i+1:]); err == nil {
			pragmas = q["_pragma"]
		}
	}
	path = strings.TrimPrefix(path, "file:")
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	var db *C.sqlite3
	rc := C.sqlite3_open_v2(cpath, &db, C.SQLITE_OPEN_READWRITE|C.SQLITE_OPEN_CREATE|C.SQLITE_OPEN_FULLMUTEX, nil)
	if rc != C.SQLITE_OK {
		msg := C.GoString(C.sqlite3_errmsg(db))
		C.sqlite3_close(db)
		return nil, fmt.Errorf("sqlite open: %s", msg)
	}
	c := &conn{db: db}
	for _, p := range pragmas {
		if _, err := c.exec("PRAGMA " + p); err != nil {
			// journal_mode may be unsupported for some filesystems; ignore pragma failures
			continue
		}
	}
	return c, nil
}

func (c *conn) errf(prefix string) error {
	return fmt.Errorf("%s: %s", prefix, C.GoString(C.sqlite3_errmsg(c.db)))
}

func (c *conn) exec(q string) (int64, error) {
	cq := C.CString(q)
	defer C.free(unsafe.Pointer(cq))
	var errmsg *C.char
	if rc := C.sqlite3_exec(c.db, cq, nil, nil, &errmsg); rc != C.SQLITE_OK {
		defer C.sqlite3_free(unsafe.Pointer(errmsg))
		return 0, errors.New(C.GoString(errmsg))
	}
	return int64(C.sqlite3_changes(c.db)), nil
}

func (c *conn) Prepare(query string) (driver.Stmt, error) {
	cq := C.CString(query)
	defer C.free(unsafe.Pointer(cq))
	var st *C.sqlite3_stmt
	if rc := C.sqlite3_prepare_v2(c.db, cq, -1, &st, nil); rc != C.SQLITE_OK {
		return nil, c.errf("prepare")
	}
	return &stmt{c: c, st: st}, nil
}

func (c *conn) Close() error { C.sqlite3_close_v2(c.db); return nil }

func (c *conn) Begin() (driver.Tx, error) {
	if _, err := c.exec("BEGIN"); err != nil {
		return nil, err
	}
	return &tx{c}, nil
}

type tx struct{ c *conn }

func (t *tx) Commit() error   { _, err := t.c.exec("COMMIT"); return err }
func (t *tx) Rollback() error { _, err := t.c.exec("ROLLBACK"); return err }

type stmt struct {
	c  *conn
	st *C.sqlite3_stmt
}

func (s *stmt) Close() error {
	C.sqlite3_finalize(s.st)
	return nil
}

func (s *stmt) NumInput() int { return int(C.sqlite3_bind_parameter_count(s.st)) }

func (s *stmt) bind(args []driver.Value) error {
	C.sqlite3_reset(s.st)
	C.sqlite3_clear_bindings(s.st)
	for i, a := range args {
		n := C.int(i + 1)
		var rc C.int
		switch v := a.(type) {
		case nil:
			rc = C.sqlite3_bind_null(s.st, n)
		case int64:
			rc = C.sqlite3_bind_int64(s.st, n, C.sqlite3_int64(v))
		case float64:
			rc = C.sqlite3_bind_double(s.st, n, C.double(v))
		case bool:
			x := 0
			if v {
				x = 1
			}
			rc = C.sqlite3_bind_int64(s.st, n, C.sqlite3_int64(x))
		case string:
			cs := C.CString(v)
			rc = C.bind_text(s.st, n, cs, C.int(len(v)))
			C.free(unsafe.Pointer(cs))
		case []byte:
			if len(v) == 0 {
				rc = C.sqlite3_bind_zeroblob(s.st, n, 0)
			} else {
				rc = C.bind_blob(s.st, n, unsafe.Pointer(&v[0]), C.int(len(v)))
			}
		default:
			return fmt.Errorf("sqlitecgo: unsupported arg type %T", a)
		}
		if rc != C.SQLITE_OK {
			return s.c.errf("bind")
		}
	}
	return nil
}

type result struct{ id, n int64 }

func (r result) LastInsertId() (int64, error) { return r.id, nil }
func (r result) RowsAffected() (int64, error) { return r.n, nil }

func (s *stmt) Exec(args []driver.Value) (driver.Result, error) {
	if err := s.bind(args); err != nil {
		return nil, err
	}
	for {
		rc := C.sqlite3_step(s.st)
		if rc == C.SQLITE_ROW {
			continue
		}
		if rc != C.SQLITE_DONE {
			err := s.c.errf("exec")
			C.sqlite3_reset(s.st)
			return nil, err
		}
		break
	}
	C.sqlite3_reset(s.st)
	return result{id: int64(C.sqlite3_last_insert_rowid(s.c.db)), n: int64(C.sqlite3_changes(s.c.db))}, nil
}

func (s *stmt) Query(args []driver.Value) (driver.Rows, error) {
	if err := s.bind(args); err != nil {
		return nil, err
	}
	return &rows{s: s}, nil
}

type rows struct{ s *stmt }

func (r *rows) Columns() []string {
	n := int(C.sqlite3_column_count(r.s.st))
	out := make([]string, n)
	for i := 0; i < n; i++ {
		out[i] = C.GoString(C.sqlite3_column_name(r.s.st, C.int(i)))
	}
	return out
}

func (r *rows) Close() error {
	C.sqlite3_reset(r.s.st)
	return nil
}

func (r *rows) Next(dest []driver.Value) error {
	rc := C.sqlite3_step(r.s.st)
	if rc == C.SQLITE_DONE {
		return io.EOF
	}
	if rc != C.SQLITE_ROW {
		return r.s.c.errf("step")
	}
	for i := range dest {
		ci := C.int(i)
		switch C.sqlite3_column_type(r.s.st, ci) {
		case C.SQLITE_INTEGER:
			dest[i] = int64(C.sqlite3_column_int64(r.s.st, ci))
		case C.SQLITE_FLOAT:
			dest[i] = float64(C.sqlite3_column_double(r.s.st, ci))
		case C.SQLITE_TEXT:
			p := C.sqlite3_column_text(r.s.st, ci)
			n := C.sqlite3_column_bytes(r.s.st, ci)
			dest[i] = C.GoStringN((*C.char)(unsafe.Pointer(p)), n)
		case C.SQLITE_BLOB:
			p := C.sqlite3_column_blob(r.s.st, ci)
			n := C.sqlite3_column_bytes(r.s.st, ci)
			dest[i] = C.GoBytes(p, n)
		default:
			dest[i] = nil
		}
	}
	return nil
}
