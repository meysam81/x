// Registers the pure-Go modernc.org/sqlite driver as a CGO-free fallback.

//go:build !cgo
// +build !cgo

package sqlite

import (
	"errors"
	"net/url"
	"strconv"
	"strings"

	sqlitedrv "modernc.org/sqlite"
	lib "modernc.org/sqlite/lib"
)

const (
	ENGINE = "sqlite"
)

// buildDSN renders the options as modernc.org/sqlite connection parameters.
func buildDSN(path string, o *connectionOption) string {
	q := url.Values{}
	if o.mode != "" {
		q.Set("mode", o.mode)
	}
	if o.journalMode != "" {
		q.Add("_pragma", "journal_mode("+strings.ToLower(o.journalMode)+")")
	}
	if o.foreignKeys {
		q.Add("_pragma", "foreign_keys(1)")
	}
	q.Add("_pragma", "busy_timeout("+strconv.FormatInt(o.busyTimeout.Milliseconds(), 10)+")")
	if o.synchronous != "" {
		q.Add("_pragma", "synchronous("+strings.ToLower(o.synchronous)+")")
	}
	if o.txLock != "" {
		q.Set("_txlock", strings.ToLower(o.txLock))
	}
	return dsn(path, q)
}

// IsUniqueViolation reports whether err is a unique, primary key or rowid
// constraint violation, however deeply it is wrapped.
func IsUniqueViolation(err error) bool {
	var se *sqlitedrv.Error
	if !errors.As(err, &se) {
		return false
	}
	switch se.Code() {
	case lib.SQLITE_CONSTRAINT_UNIQUE, lib.SQLITE_CONSTRAINT_PRIMARYKEY, lib.SQLITE_CONSTRAINT_ROWID:
		return true
	}
	return false
}
