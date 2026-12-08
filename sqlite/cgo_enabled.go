// Registers the CGO-based mattn/go-sqlite3 driver as the SQLite engine.

//go:build cgo
// +build cgo

package sqlite

import (
	"net/url"
	"strconv"
	"strings"

	_ "github.com/mattn/go-sqlite3"
)

const (
	ENGINE = "sqlite3"
)

// buildDSN renders the options as mattn/go-sqlite3 connection parameters.
func buildDSN(path string, o *connectionOption) string {
	q := url.Values{}
	if o.mode != "" {
		q.Set("mode", o.mode)
	}
	if o.journalMode != "" {
		q.Set("_journal_mode", strings.ToUpper(o.journalMode))
	}
	if o.foreignKeys {
		q.Set("_foreign_keys", "1")
	}
	q.Set("_busy_timeout", strconv.FormatInt(o.busyTimeout.Milliseconds(), 10))
	if o.synchronous != "" {
		q.Set("_synchronous", strings.ToUpper(o.synchronous))
	}
	if o.txLock != "" {
		q.Set("_txlock", strings.ToLower(o.txLock))
	}
	return dsn(path, q)
}
