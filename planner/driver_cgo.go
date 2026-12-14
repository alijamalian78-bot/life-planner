//go:build cgosqlite

package planner

// Optional driver for machines that have gcc and libsqlite3 (build with -tags cgosqlite).
import _ "lifeplanner/planner/sqlitecgo"

const sqliteDriver = "sqlitecgo"
