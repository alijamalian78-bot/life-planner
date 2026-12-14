package planner

import (
	"database/sql"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// ---------------------------------------------------------------- Row

// Row is one database row. Values are int64, float64, string, []byte or nil.
// It is a map so templates can say {{ .title }}.
type Row map[string]any

func toInt(v any) int {
	switch x := v.(type) {
	case nil:
		return 0
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	case bool:
		if x {
			return 1
		}
		return 0
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(x))
		if err != nil {
			f, err2 := strconv.ParseFloat(strings.TrimSpace(x), 64)
			if err2 != nil {
				return 0
			}
			return int(f)
		}
		return n
	case []byte:
		return toInt(string(x))
	}
	return 0
}

func toStr(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case []byte:
		return string(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case int:
		return strconv.Itoa(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

func toFloat(v any) float64 {
	switch x := v.(type) {
	case nil:
		return 0
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case float64:
		return x
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f
	}
	return 0
}

// I, S, F read a column as int / string / float64 (NULL -> 0 / "" / 0).
func (r Row) I(k string) int     { return toInt(r[k]) }
func (r Row) S(k string) string  { return toStr(r[k]) }
func (r Row) F(k string) float64 { return toFloat(r[k]) }

// Conversion helpers usable anywhere: Int(x), Str(x), Float(x).
func Int(v any) int       { return toInt(v) }
func Str(v any) string    { return toStr(v) }
func Float(v any) float64 { return toFloat(v) }

// ---------------------------------------------------------------- Store

type execer interface {
	Query(query string, args ...any) (*sql.Rows, error)
	Exec(query string, args ...any) (sql.Result, error)
}

// Store is the per-request database handle. All query helpers panic with dbError on
// unexpected failures (the HTTP layer turns that into a 500); the Try* variants return
// the error so callers can react to constraint violations.
type Store struct {
	db   *sql.DB
	ex   execer
	inTx bool
	Loc  *time.Location // user time zone, nil = server local
	IP   string         // client address (activity log)
}

type dbError struct{ err error }

func (e dbError) Error() string { return "database: " + e.err.Error() }

func NewStore(db *sql.DB) *Store { return &Store{db: db, ex: db} }

func (s *Store) rows(query string, args []any) ([]Row, error) {
	rs, err := s.ex.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	cols, err := rs.Columns()
	if err != nil {
		return nil, err
	}
	out := []Row{}
	for rs.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rs.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make(Row, len(cols))
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				row[c] = string(b)
			} else {
				row[c] = vals[i]
			}
		}
		out = append(out, row)
	}
	return out, rs.Err()
}

// Q returns all rows (never nil).
func (s *Store) Q(query string, args ...any) []Row {
	r, err := s.rows(query, args)
	if err != nil {
		panic(dbError{err})
	}
	return r
}

// One returns the first row or nil.
func (s *Store) One(query string, args ...any) Row {
	r := s.Q(query, args...)
	if len(r) == 0 {
		return nil
	}
	return r[0]
}

// Val returns the first column of the first row, or nil.
func (s *Store) Val(query string, args ...any) any { return s.valFirst(query, args) }

// ValInt / ValStr are Val converted.
func (s *Store) ValInt(query string, args ...any) int    { return toInt(s.valFirst(query, args)) }
func (s *Store) ValStr(query string, args ...any) string { return toStr(s.valFirst(query, args)) }

// valFirst returns the first selected column even when the row has several columns.
func (s *Store) valFirst(query string, args []any) any {
	rs, err := s.ex.Query(query, args...)
	if err != nil {
		panic(dbError{err})
	}
	defer rs.Close()
	cols, _ := rs.Columns()
	if !rs.Next() {
		return nil
	}
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if err := rs.Scan(ptrs...); err != nil {
		panic(dbError{err})
	}
	if b, ok := vals[0].([]byte); ok {
		return string(b)
	}
	return vals[0]
}

// Exec runs a statement and returns the number of affected rows.
func (s *Store) Exec(query string, args ...any) int {
	n, err := s.TryExec(query, args...)
	if err != nil {
		panic(dbError{err})
	}
	return n
}

func (s *Store) TryExec(query string, args ...any) (int, error) {
	res, err := s.ex.Exec(query, args...)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// Insert runs an INSERT and returns the new row id.
func (s *Store) Insert(query string, args ...any) int {
	id, err := s.TryInsert(query, args...)
	if err != nil {
		panic(dbError{err})
	}
	return id
}

func (s *Store) TryInsert(query string, args ...any) (int, error) {
	res, err := s.ex.Exec(query, args...)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	return int(id), nil
}

// IsConstraint reports whether err is a UNIQUE / FOREIGN KEY / CHECK / NOT NULL violation.
func IsConstraint(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "constraint")
}

// Tx runs fn inside a transaction (nested calls just run fn). A returned error or a panic rolls back.
func (s *Store) Tx(fn func() error) (err error) {
	if s.inTx {
		return fn()
	}
	tx, e := s.db.Begin()
	if e != nil {
		panic(dbError{e})
	}
	s.ex, s.inTx = tx, true
	done := false
	defer func() {
		s.ex, s.inTx = s.db, false
		if !done {
			_ = tx.Rollback()
		}
	}()
	if err = fn(); err != nil {
		return err
	}
	if e := tx.Commit(); e != nil {
		panic(dbError{e})
	}
	done = true
	return nil
}

// InList returns "?,?,?" and the args for an IN (...) clause.
func InList[T any](vals []T) (string, []any) {
	ph := make([]string, len(vals))
	args := make([]any, len(vals))
	for i, v := range vals {
		ph[i] = "?"
		args[i] = v
	}
	return strings.Join(ph, ","), args
}

// ---------------------------------------------------------------- opening / migrations

// DataDir is where the database, avatars and the secret key live (PLANNER_DATA_DIR, default ./instance).
func DataDir() string {
	d := os.Getenv("PLANNER_DATA_DIR")
	if d == "" {
		d = "instance"
	}
	abs, err := filepath.Abs(d)
	if err == nil {
		d = abs
	}
	_ = os.MkdirAll(d, 0o755)
	return d
}

// DBPath is PLANNER_DB or <data dir>/app.db.
func DBPath() string {
	if p := os.Getenv("PLANNER_DB"); p != "" {
		return p
	}
	return filepath.Join(DataDir(), "app.db")
}

// OpenDB opens path (":memory:" works) with foreign keys on, WAL and a busy timeout, then applies migrations.
// A single connection is used: SQLite allows one writer anyway and it keeps transactions simple.
func OpenDB(path string) (*sql.DB, []string, error) {
	dsn := path
	if path == ":memory:" {
		dsn = "file::memory:"
	}
	pr := "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	if path != ":memory:" {
		pr += "&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	}
	if strings.Contains(dsn, "?") {
		dsn += "&" + pr
	} else {
		dsn += "?" + pr
	}
	db, err := sql.Open(sqliteDriver, dsn)
	if err != nil {
		return nil, nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	applied, err := migrate(db)
	if err != nil {
		db.Close()
		return nil, nil, err
	}
	return db, applied, nil
}

func migrate(db *sql.DB) ([]string, error) {
	if _, err := db.Exec("CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY, applied_at TEXT NOT NULL)"); err != nil {
		return nil, err
	}
	done := map[string]bool{}
	rs, err := db.Query("SELECT version FROM schema_migrations")
	if err != nil {
		return nil, err
	}
	for rs.Next() {
		var v string
		if err := rs.Scan(&v); err != nil {
			rs.Close()
			return nil, err
		}
		done[v] = true
	}
	rs.Close()
	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	var applied []string
	for _, n := range names {
		if done[n] || !strings.HasSuffix(n, ".sql") {
			continue
		}
		body, err := migrationFS.ReadFile("migrations/" + n)
		if err != nil {
			return applied, err
		}
		tx, err := db.Begin()
		if err != nil {
			return applied, err
		}
		for _, stmt := range splitStatements(string(body)) {
			if _, err := tx.Exec(stmt); err != nil {
				tx.Rollback()
				return applied, fmt.Errorf("migration %s: %w", n, err)
			}
		}
		if _, err := tx.Exec("INSERT INTO schema_migrations VALUES (?, datetime('now'))", n); err != nil {
			tx.Rollback()
			return applied, err
		}
		if err := tx.Commit(); err != nil {
			return applied, err
		}
		applied = append(applied, n)
	}
	return applied, nil
}

// splitStatements splits a migration file on ';' at the end of a line (files hold plain statements, no triggers).
func splitStatements(sqlText string) []string {
	var out []string
	var buf strings.Builder
	for _, line := range strings.Split(sqlText, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--") {
			continue
		}
		buf.WriteString(line)
		buf.WriteString("\n")
		if strings.HasSuffix(strings.TrimSpace(line), ";") {
			if s := strings.TrimSpace(buf.String()); s != "" {
				out = append(out, s)
			}
			buf.Reset()
		}
	}
	if s := strings.TrimSpace(buf.String()); s != "" {
		out = append(out, s)
	}
	return out
}
