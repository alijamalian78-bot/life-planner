//go:build !cgosqlite

package planner

// Default driver: modernc.org/sqlite is pure Go (no C compiler needed), works on Windows and Android.
import _ "modernc.org/sqlite"

const sqliteDriver = "sqlite"
