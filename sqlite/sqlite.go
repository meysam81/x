// Package sqlite provides a SQLite database connection factory with sensible defaults.
// It uses mattn/go-sqlite3 when CGO is enabled, or modernc.org/sqlite as a pure-Go
// fallback, selected automatically via build tags.
//
// Every option below is applied to each pooled connection, under both drivers:
//
//   - WithJournalMode: default "wal" for writable files, unset for ":memory:"
//     and mode "ro"; "" leaves the SQLite default. One of delete, truncate, persist, memory, wal, off.
//   - WithBusyTimeout: default 5s; 0 means do not wait.
//   - WithForeignKeys: default off (SQLite's own default); true enforces them.
//   - WithSynchronous: default unset (SQLite's own default); one of off,
//     normal, full, extra.
//   - WithTxLock: default unset (deferred); one of deferred, immediate,
//     exclusive.
//   - WithMode: ro, rw, rwc or memory; default "rwc" for files, "memory" for
//     ":memory:". "ro" creates no file and sets no journal mode. WithMode and
//     WithJournalMode take effect on every connection.
//   - WithConnMaxLifetime, WithConnMaxIdleTime, WithConnMaxOpen: pool limits.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type connectionOption struct {
	connMaxLifetime int
	connMaxIdleTime int
	connMaxOpen     int
	mode            string
	journalMode     string
	journalModeSet  bool
	foreignKeys     bool
	busyTimeout     time.Duration
	synchronous     string
	txLock          string
}

var (
	journalModes  = []string{"delete", "truncate", "persist", "memory", "wal", "off"}
	synchronouses = []string{"off", "normal", "full", "extra"}
	txLocks       = []string{"deferred", "immediate", "exclusive"}
	modes         = []string{"ro", "rw", "rwc", "memory"}
)

func WithConnMaxLifetime(connMaxLifetime int) func(*connectionOption) {
	return func(opt *connectionOption) {
		opt.connMaxLifetime = connMaxLifetime
	}
}

func WithConnMaxIdleTime(connMaxIdleTime int) func(*connectionOption) {
	return func(opt *connectionOption) {
		opt.connMaxIdleTime = connMaxIdleTime
	}
}

func WithConnMaxOpen(connMaxOpen int) func(*connectionOption) {
	return func(opt *connectionOption) {
		opt.connMaxOpen = connMaxOpen
	}
}

func WithMode(mode string) func(*connectionOption) {
	return func(opt *connectionOption) {
		opt.mode = mode
	}
}

func WithJournalMode(journalMode string) func(*connectionOption) {
	return func(opt *connectionOption) {
		opt.journalMode = journalMode
		opt.journalModeSet = true
	}
}

// WithForeignKeys turns foreign key enforcement on or off for every connection.
func WithForeignKeys(on bool) func(*connectionOption) {
	return func(opt *connectionOption) {
		opt.foreignKeys = on
	}
}

// WithBusyTimeout sets how long a connection waits on a locked database.
// Zero means do not wait.
func WithBusyTimeout(d time.Duration) func(*connectionOption) {
	return func(opt *connectionOption) {
		opt.busyTimeout = d
	}
}

// WithSynchronous sets PRAGMA synchronous: off, normal, full or extra.
func WithSynchronous(mode string) func(*connectionOption) {
	return func(opt *connectionOption) {
		opt.synchronous = mode
	}
}

// WithTxLock sets the transaction lock behaviour of BEGIN:
// deferred, immediate or exclusive.
func WithTxLock(mode string) func(*connectionOption) {
	return func(opt *connectionOption) {
		opt.txLock = mode
	}
}

// validate rejects values SQLite would silently ignore or misapply.
func (o *connectionOption) validate() error {
	if o.mode != "" && !slices.Contains(modes, o.mode) {
		return fmt.Errorf("sqlite: invalid mode %q", o.mode)
	}
	if o.journalMode != "" && !slices.Contains(journalModes, strings.ToLower(o.journalMode)) {
		return fmt.Errorf("sqlite: invalid journal mode %q", o.journalMode)
	}
	if o.synchronous != "" && !slices.Contains(synchronouses, strings.ToLower(o.synchronous)) {
		return fmt.Errorf("sqlite: invalid synchronous mode %q", o.synchronous)
	}
	if o.txLock != "" && !slices.Contains(txLocks, strings.ToLower(o.txLock)) {
		return fmt.Errorf("sqlite: invalid tx lock %q", o.txLock)
	}
	if o.busyTimeout < 0 {
		return fmt.Errorf("sqlite: negative busy timeout %v", o.busyTimeout)
	}
	return nil
}

// dsn joins the path and encoded query. File databases use the "file:" URI
// form with an escaped path so "?", "#" and spaces survive; ":memory:" stays plain.
func dsn(path string, query url.Values) string {
	base := path
	if path != ":memory:" {
		base = "file:" + (&url.URL{Path: filepath.Clean(path)}).EscapedPath()
	}
	if len(query) == 0 {
		return base
	}
	return base + "?" + query.Encode()
}

// NewDB creates a new SQLite database connection with the specified options.
// Provide dbPath as a relative or absolute path to the database file,
// or use ":memory:" for an in-memory database.
// For example "test.db", "./my/relative/path/to/test.db", "/absolute/path/to/test.db",
// or ":memory:".
// For options, you can use the provided functions to set the connection parameters.
func NewDB(ctx context.Context, dbPath string, opts ...func(*connectionOption)) (*sql.DB, error) {
	if dbPath == "" {
		return nil, errors.New("filepath is empty")
	}

	inMemory := dbPath == ":memory:"

	options := &connectionOption{
		connMaxLifetime: 600,
		connMaxIdleTime: 60,
		connMaxOpen:     1,
		mode:            "rwc",
		busyTimeout:     5 * time.Second,
	}
	if inMemory {
		options.mode = "memory"
	}
	for _, opt := range opts {
		opt(options)
	}
	// WAL is the default for writable files only: a read-only open must not
	// try to change the journal mode, and ":memory:" has no journal to switch.
	if !options.journalModeSet && !inMemory && options.mode != "ro" {
		options.journalMode = "wal"
	}
	if err := options.validate(); err != nil {
		return nil, err
	}

	if !inMemory && options.mode != "ro" {
		f, err := os.OpenFile(dbPath, os.O_RDWR|os.O_CREATE, 0o644)
		if err != nil {
			return nil, err
		}
		if err := f.Close(); err != nil {
			return nil, err
		}
	}

	db, err := sql.Open(ENGINE, buildDSN(dbPath, options))
	if err != nil {
		return nil, err
	}

	db.SetConnMaxIdleTime(time.Duration(options.connMaxIdleTime) * time.Second)
	db.SetConnMaxLifetime(time.Duration(options.connMaxLifetime) * time.Second)
	db.SetMaxIdleConns(options.connMaxOpen)
	db.SetMaxOpenConns(options.connMaxOpen)

	if err := db.PingContext(ctx); err != nil {
		return nil, errors.Join(err, db.Close())
	}

	return db, nil
}
