"""SQLite access: one connection per request, forward-only SQL migrations, tiny query helpers."""
import os
import sqlite3
from pathlib import Path

from flask import g

BASE_DIR = Path(__file__).resolve().parent
MIGRATIONS = BASE_DIR / "migrations"


def data_dir() -> Path:
    """Where the database, avatars and the secret key live. On Android this is the app's private folder."""
    d = Path(os.environ.get("PLANNER_DATA_DIR", BASE_DIR / "instance"))
    d.mkdir(parents=True, exist_ok=True)
    return d


def db_path() -> Path:
    return Path(os.environ.get("PLANNER_DB", data_dir() / "app.db"))


def connect(path=None) -> sqlite3.Connection:
    conn = sqlite3.connect(str(path or db_path()), timeout=5, isolation_level=None)  # autocommit; we BEGIN explicitly
    conn.row_factory = sqlite3.Row
    conn.execute("PRAGMA foreign_keys = ON")
    conn.execute("PRAGMA busy_timeout = 5000")
    try:
        conn.execute("PRAGMA journal_mode = WAL")
        conn.execute("PRAGMA synchronous = NORMAL")
    except sqlite3.DatabaseError:
        pass
    return conn


def get_db() -> sqlite3.Connection:
    if "db" not in g:
        g.db = connect()
    return g.db


def close_db(_exc=None):
    conn = g.pop("db", None)
    if conn is not None:
        conn.close()


def init_db(path=None) -> list:
    """Apply pending migrations/NNN_*.sql in order; returns the versions applied now."""
    conn = connect(path)
    applied = []
    try:
        conn.execute("CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY, applied_at TEXT NOT NULL)")
        done = {r[0] for r in conn.execute("SELECT version FROM schema_migrations")}
        for f in sorted(MIGRATIONS.glob("*.sql")):
            if f.name in done:
                continue
            conn.execute("BEGIN IMMEDIATE")
            try:
                # executescript() would COMMIT first, so split on our own: the files hold simple statements only.
                for stmt in _statements(f.read_text(encoding="utf-8")):
                    conn.execute(stmt)
                conn.execute("INSERT INTO schema_migrations VALUES (?, datetime('now'))", (f.name,))
                conn.execute("COMMIT")
            except Exception:
                conn.execute("ROLLBACK")
                raise
            applied.append(f.name)
    finally:
        conn.close()
    return applied


def _statements(sql: str):
    buf = ""
    for line in sql.splitlines():
        if line.strip().startswith("--"):
            continue
        buf += line + "\n"
        if sqlite3.complete_statement(buf):
            if buf.strip():
                yield buf.strip()
            buf = ""
    if buf.strip():
        yield buf.strip()


# ---------------------------------------------------------------- helpers
def q(sql, params=()):
    return get_db().execute(sql, params).fetchall()


def one(sql, params=()):
    return get_db().execute(sql, params).fetchone()


def val(sql, params=()):
    r = get_db().execute(sql, params).fetchone()
    return None if r is None else r[0]


def exe(sql, params=()) -> int:
    return get_db().execute(sql, params).rowcount


def insert(sql, params=()) -> int:
    return get_db().execute(sql, params).lastrowid


class transaction:
    """with transaction(): ...  (BEGIN IMMEDIATE ... COMMIT / ROLLBACK)"""

    def __enter__(self):
        get_db().execute("BEGIN IMMEDIATE")

    def __exit__(self, exc_type, *_):
        get_db().execute("ROLLBACK" if exc_type else "COMMIT")
        return False


def rows(sql, params=()):
    """Like q() but plain dicts (mutable, Jinja-friendly)."""
    return [dict(r) for r in get_db().execute(sql, params).fetchall()]


def row(sql, params=()):
    r = get_db().execute(sql, params).fetchone()
    return dict(r) if r else None
