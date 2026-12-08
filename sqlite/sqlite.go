// Package sqlite provides a SQLite database connection factory with sensible defaults.
// It uses mattn/go-sqlite3 when CGO is enabled, or modernc.org/sqlite as a pure-Go
// fallback, selected automatically via build tags.
//
// NewDB accepts a plain filesystem path or ":memory:". A "file:" URI is
// refused (the factory builds the URI itself); a database path never starts
// with "file:".
//
// Every option below is applied to each pooled connection, under both drivers:
//
//   - WithJournalMode: default "wal" for writable files, unset for ":memory:"
//     and mode "ro"; "" leaves the SQLite default. One of delete, truncate, persist, memory, wal, off.
//   - WithBusyTimeout: default 5s; 0 means do not wait; a positive value under
//     1ms is rounded up to 1ms; values above math.MaxInt32 milliseconds are rejected.
//   - WithForeignKeys: default off (SQLite's own default); true enforces them.
//   - WithSynchronous: default unset, so the driver decides: mattn/go-sqlite3
//     (CGO) forces normal, modernc.org/sqlite leaves SQLite's full. One of off,
//     normal, full, extra.
//   - WithTxLock: default unset (deferred); one of deferred, immediate,
//     exclusive.
//   - WithMode: ro, rw, rwc or memory; default "rwc" for files, "memory" for
//     ":memory:". Only "rwc" creates a missing file: "ro" and "rw" fail on a
//     missing file, "memory" never touches the filesystem. "ro" and "memory"
//     set no journal mode. The mode is matched case-sensitively (SQLite
//     compares it exactly); journal mode, synchronous and tx lock are not.
//     WithMode and WithJournalMode take effect on every connection.
//   - WithConnMaxLifetime, WithConnMaxIdleTime, WithConnMaxOpen: pool limits.
//
// # Upgrading and operating
//
// WAL really applies. Earlier releases never applied the journal mode they
// claimed (the DSN keys were unknown to both drivers), so existing databases
// are in rollback-journal mode. The first open after upgrading converts the
// file to WAL, and the setting is persistent in the file.
// WithJournalMode("delete") opts out.
//
// A plain file copy is no longer a complete backup. In WAL mode committed data
// may live in the -wal file until a checkpoint. Back up with VACUUM INTO, the
// SQLite online backup (.backup), or copy the .db, -wal and -shm files together
// while no process has the database open. Downgrading leaves -wal and -shm
// files beside the database.
//
// Transactions are deferred by default. A transaction that reads, then writes,
// fails at once with SQLITE_BUSY when another connection has written since its
// first read; the busy timeout is not consulted. Under 4 writers, 6 readers and
// one long reader for 30 s, about 79% of write attempts failed with the cgo
// driver and about 99% with the pure-Go driver. Start such transactions with
// WithTxLock("immediate"), or write in one statement.
//
// Under WithTxLock("immediate") every transaction takes the write lock when it
// begins, so a long transaction that only reads starves every writer (a
// concurrent writer gets "database is locked" after the busy timeout), on both
// drivers. The one exception is the pure-Go driver (modernc.org/sqlite) with a
// transaction opened with sql.TxOptions{ReadOnly: true}, which does not block
// writers; the cgo driver (mattn/go-sqlite3) takes the lock even then. Under
// immediate, read outside a transaction or keep read transactions short.
//
// ":memory:" lives in one connection. The pool closes a connection idle for
// 60 s (WithConnMaxIdleTime, in seconds) or older than 600 s
// (WithConnMaxLifetime, in seconds), and the database goes with it; with
// WithConnMaxOpen above 1 each connection has its own empty database. For an
// in-memory database set both durations to 0 (unlimited) and keep one
// connection. "file::memory:?cache=shared" is refused.
//
// Also true now: the default busy timeout is 5 s under both drivers (the
// pure-Go build used 0), foreign keys stay off unless WithForeignKeys(true),
// and "file:" paths are refused.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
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

// WithMode sets the SQLite open mode: ro, rw, rwc or memory. The value is
// matched case-sensitively. See the package documentation for what each
// mode does to the file.
func WithMode(mode string) func(*connectionOption) {
	return func(opt *connectionOption) {
		opt.mode = mode
	}
}

// WithJournalMode sets PRAGMA journal_mode: delete, truncate, persist, memory,
// wal or off (case-insensitive). An empty string leaves SQLite's default
// (delete) instead of the WAL default of writable file databases. A database
// in another mode is converted to WAL on its first open unless this opts out.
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
// deferred, immediate or exclusive. The package documentation explains why a
// read-then-write transaction wants immediate, and how the cgo and pure-Go
// drivers differ under it.
func WithTxLock(mode string) func(*connectionOption) {
	return func(opt *connectionOption) {
		opt.txLock = mode
	}
}

// validate rejects values SQLite would silently ignore or misapply, and
// rounds a positive busy timeout under 1ms up to 1ms (the pragma is in whole
// milliseconds, so it would otherwise read back as "do not wait").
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
	if o.busyTimeout > math.MaxInt32*time.Millisecond {
		return fmt.Errorf("sqlite: busy timeout %v exceeds %d ms", o.busyTimeout, math.MaxInt32)
	}
	if o.busyTimeout > 0 && o.busyTimeout < time.Millisecond {
		o.busyTimeout = time.Millisecond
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

// createIfMissing creates the database file when absent. Only mode "rwc"
// does this; the other modes leave a missing file to the driver (ro, rw: fail;
// memory: no file at all). 0o666 minus the umask matches os.Create, so
// group-shared databases stay writable.
func createIfMissing(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o666)
	if err != nil {
		return err
	}
	return f.Close()
}

// resolveOptions applies the defaults and the caller's options, then validates.
func resolveOptions(inMemory bool, opts []func(*connectionOption)) (*connectionOption, error) {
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
	// try to change the journal mode, and a memory database has no journal to switch.
	if !options.journalModeSet && !inMemory && options.mode != "ro" && options.mode != "memory" {
		options.journalMode = "wal"
	}
	if err := options.validate(); err != nil {
		return nil, err
	}
	return options, nil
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

	if strings.HasPrefix(strings.ToLower(dbPath), "file:") {
		return nil, errors.New(`sqlite: "file:" paths are not supported: pass a plain filesystem path or ":memory:"`)
	}

	inMemory := dbPath == ":memory:"
	options, err := resolveOptions(inMemory, opts)
	if err != nil {
		return nil, err
	}

	if !inMemory && (options.mode == "rwc" || options.mode == "") {
		if err := createIfMissing(dbPath); err != nil {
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
