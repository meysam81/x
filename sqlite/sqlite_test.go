package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

func closeOrFail(t *testing.T, c interface{ Close() error }) {
	t.Helper()
	if err := c.Close(); err != nil {
		t.Errorf("close: %v", err)
	}
}

func openTemp(t *testing.T, opts ...func(*connectionOption)) *sql.DB {
	t.Helper()
	return openAt(t, filepath.Join(t.TempDir(), "a.db"), opts...)
}

func openAt(t *testing.T, path string, opts ...func(*connectionOption)) *sql.DB {
	t.Helper()
	db, err := NewDB(context.Background(), path, opts...)
	if err != nil {
		t.Fatalf("NewDB(%q): %v", path, err)
	}
	t.Cleanup(func() { closeOrFail(t, db) })
	return db
}

// pragma reads a PRAGMA on a fresh connection while two others are held open,
// proving the setting is per connection and not a one-off Exec.
func pragma(t *testing.T, db *sql.DB, name string) string {
	t.Helper()
	ctx := context.Background()
	db.SetMaxOpenConns(3)
	db.SetMaxIdleConns(3)
	c1, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer closeOrFail(t, c1)
	c2, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer closeOrFail(t, c2)
	c3, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer closeOrFail(t, c3)
	var v string
	if err := c3.QueryRowContext(ctx, "PRAGMA "+name).Scan(&v); err != nil {
		t.Fatalf("PRAGMA %s: %v", name, err)
	}
	return strings.ToLower(v)
}

func TestDefaults(t *testing.T) {
	db := openTemp(t)
	for name, want := range map[string]string{"journal_mode": "wal", "busy_timeout": "5000", "foreign_keys": "0"} {
		if got := pragma(t, db, name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestNonDefaults(t *testing.T) {
	db := openTemp(t,
		WithJournalMode("truncate"), WithForeignKeys(true),
		WithBusyTimeout(1234*time.Millisecond), WithSynchronous("full"))
	for name, want := range map[string]string{"journal_mode": "truncate", "foreign_keys": "1", "busy_timeout": "1234", "synchronous": "2"} {
		if got := pragma(t, db, name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestBusyTimeoutZero(t *testing.T) {
	db := openTemp(t, WithBusyTimeout(0))
	if got := pragma(t, db, "busy_timeout"); got != "0" {
		t.Errorf("busy_timeout = %q, want 0", got)
	}
}

func TestTxLockImmediate(t *testing.T) {
	db := openTemp(t, WithTxLock("immediate"), WithBusyTimeout(0))
	db.SetMaxOpenConns(2)
	ctx := context.Background()
	tx1, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tx1.Rollback(); err != nil {
			t.Errorf("rollback: %v", err)
		}
	})
	tx2, err := db.BeginTx(ctx, nil)
	if err == nil {
		if rerr := tx2.Rollback(); rerr != nil {
			t.Errorf("rollback: %v", rerr)
		}
		t.Fatal("second immediate transaction began while the first held the write lock")
	}
	msg := strings.ToLower(err.Error())
	if !strings.Contains(msg, "busy") && !strings.Contains(msg, "locked") {
		t.Errorf("error = %v, want busy or locked", err)
	}
}

func TestMemoryStillOpens(t *testing.T) {
	db, err := NewDB(context.Background(), ":memory:", WithForeignKeys(true))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeOrFail(t, db) })
	if err := db.Ping(); err != nil {
		t.Fatal(err)
	}
	var v string
	if err := db.QueryRow("PRAGMA foreign_keys").Scan(&v); err != nil || v != "1" {
		t.Errorf("foreign_keys = %q, err %v, want 1", v, err)
	}
}

func TestPathSpecialChars(t *testing.T) {
	t.Run("double slash", func(t *testing.T) {
		db := openAt(t, "/"+filepath.Join(t.TempDir(), "a.db"))
		if got := pragma(t, db, "journal_mode"); got != "wal" {
			t.Errorf("journal_mode = %q, want wal", got)
		}
	})
	for _, dir := range []string{"a b", "a?b", "a#b"} {
		t.Run(dir, func(t *testing.T) {
			d := filepath.Join(t.TempDir(), dir)
			if err := os.Mkdir(d, 0o755); err != nil {
				t.Fatal(err)
			}
			db := openAt(t, filepath.Join(d, "a.db"))
			if got := pragma(t, db, "journal_mode"); got != "wal" {
				t.Errorf("journal_mode = %q, want wal", got)
			}
		})
	}
}

func TestInvalidValues(t *testing.T) {
	cases := map[string]func(*connectionOption){
		"synchronous":  WithSynchronous("bogus"),
		"tx lock":      WithTxLock("bogus"),
		"journal mode": WithJournalMode("bogus"),
		"mode":         WithMode("bogus"),
	}
	for name, opt := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "a.db")
			if db, err := NewDB(context.Background(), path, opt); err == nil {
				closeOrFail(t, db)
				t.Fatal("NewDB accepted an invalid value")
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Errorf("file created despite invalid option (stat err %v)", err)
			}
		})
	}
}

func TestFileURIRefused(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for _, p := range []string{"file:app.db", "FILE:app.db", "file::memory:"} {
		if db, err := NewDB(context.Background(), p); err == nil {
			closeOrFail(t, db)
			t.Errorf("NewDB(%q) accepted a file: path", p)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("files created: %v", entries)
	}
}

func TestModeRwMissingFileFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.db")
	if db, err := NewDB(context.Background(), path, WithMode("rw")); err == nil {
		closeOrFail(t, db)
		t.Fatal("opened a missing file with mode rw")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("file created for mode rw (stat err %v)", err)
	}
}

func TestModeRwExistingFileOpens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.db")
	openAt(t, path)
	db := openAt(t, path, WithMode("rw"))
	if _, err := db.Exec("CREATE TABLE t (id INTEGER)"); err != nil {
		t.Fatal(err)
	}
}

func TestModeMemoryWithPathCreatesNoFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.db")
	db := openAt(t, path, WithMode("memory"))
	if err := db.Ping(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("file created for mode memory (stat err %v)", err)
	}
}

func TestBusyTimeoutBounds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.db")
	if db, err := NewDB(context.Background(), path, WithBusyTimeout(math.MaxInt64)); err == nil {
		closeOrFail(t, db)
		t.Error("accepted a busy timeout above MaxInt32 ms")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("file created despite invalid timeout (stat err %v)", err)
	}
	db := openTemp(t, WithBusyTimeout(500*time.Microsecond))
	if got := pragma(t, db, "busy_timeout"); got != "1" {
		t.Errorf("busy_timeout = %q, want 1", got)
	}
}

func TestJournalModeEmptyLeavesDefault(t *testing.T) {
	db := openTemp(t, WithJournalMode(""))
	if got := pragma(t, db, "journal_mode"); got != "delete" {
		t.Errorf("journal_mode = %q, want delete", got)
	}
}

func TestProbeFileClosed(t *testing.T) {
	if _, err := os.ReadDir("/proc/self/fd"); err != nil {
		t.Skip("/proc/self/fd not available")
	}
	old := debug.SetGCPercent(-1)
	t.Cleanup(func() { debug.SetGCPercent(old) })

	path := filepath.Join(t.TempDir(), "probe.db")
	db, err := NewDB(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal(err)
	}
	open := 0
	for _, e := range entries {
		if target, err := os.Readlink(filepath.Join("/proc/self/fd", e.Name())); err == nil && strings.HasPrefix(target, path) {
			open++
		}
	}
	if open != 0 {
		t.Errorf("%d descriptors still open on %s", open, path)
	}
}

func TestReadOnlyMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.db")
	rw := openAt(t, path)
	if _, err := rw.Exec("CREATE TABLE t (id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	if _, err := rw.Exec("INSERT INTO t VALUES (1)"); err != nil {
		t.Fatal(err)
	}

	ro := openAt(t, path, WithMode("ro"))
	var n int
	if err := ro.QueryRow("SELECT COUNT(*) FROM t").Scan(&n); err != nil || n != 1 {
		t.Fatalf("read on ro: n=%d err=%v", n, err)
	}
	if _, err := ro.Exec("INSERT INTO t VALUES (2)"); err == nil {
		t.Error("write succeeded on a read-only connection")
	}
	if got := pragma(t, ro, "journal_mode"); got != "wal" {
		t.Errorf("journal_mode = %q, want the existing wal", got)
	}
}

func TestReadOnlyMissingFileNotCreated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.db")
	if db, err := NewDB(context.Background(), path, WithMode("ro")); err == nil {
		closeOrFail(t, db)
		t.Fatal("opened a missing file read-only")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("file created for a read-only open (stat err %v)", err)
	}
}

func TestIsUniqueViolation(t *testing.T) {
	db := openTemp(t, WithForeignKeys(true))
	for _, stmt := range []string{
		"CREATE TABLE t(id INTEGER PRIMARY KEY, u TEXT UNIQUE, n TEXT NOT NULL, r INTEGER REFERENCES t(id))",
		"CREATE TABLE r(a TEXT)",
		"INSERT INTO t(id, u, n) VALUES (1, 'x', 'n')",
		"INSERT INTO r(rowid, a) VALUES (1, 'a')",
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	insert := func(q string) error {
		_, err := db.Exec(q)
		return err
	}
	dupID := insert("INSERT INTO t(id, u, n) VALUES (1, 'y', 'n')")
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"plain error", errors.New("x"), false},
		{"duplicate primary key", dupID, true},
		{"duplicate unique column", insert("INSERT INTO t(id, u, n) VALUES (2, 'x', 'n')"), true},
		{"duplicate rowid", insert("INSERT INTO r(rowid, a) VALUES (1, 'b')"), true},
		{"wrapped", fmt.Errorf("insert: %w", dupID), true},
		{"not null", insert("INSERT INTO t(id, u) VALUES (3, 'z')"), false},
		{"foreign key", insert("INSERT INTO t(id, u, n, r) VALUES (4, 'w', 'n', 99)"), false},
	}
	for _, c := range cases {
		if c.name != "nil" && c.name != "plain error" && c.err == nil {
			t.Errorf("%s: statement unexpectedly succeeded", c.name)
		}
		if got := IsUniqueViolation(c.err); got != c.want {
			t.Errorf("%s: IsUniqueViolation(%v) = %v, want %v", c.name, c.err, got, c.want)
		}
	}
}

// An existing rollback-journal database converts to WAL on the first open
// with the default options, and stays WAL.
func TestDefaultOpenConvertsRollbackJournalToWAL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	legacy := openAt(t, path, WithJournalMode("delete"))
	if got := pragma(t, legacy, "journal_mode"); got != "delete" {
		t.Fatalf("journal_mode = %q, want delete", got)
	}
	if _, err := legacy.Exec("CREATE TABLE kept (id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	closeOrFail(t, legacy)

	db := openAt(t, path)
	if got := pragma(t, db, "journal_mode"); got != "wal" {
		t.Fatalf("journal_mode after reopening with defaults = %q, want wal", got)
	}
	var n int
	if err := db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name = 'kept'").Scan(&n); err != nil || n != 1 {
		t.Fatalf("table after conversion: count = %d, err = %v", n, err)
	}
}

// ":memory:" is one database per connection, so a second connection sees
// none of the first one's tables.
func TestMemoryDatabaseIsPerConnection(t *testing.T) {
	ctx := context.Background()
	db := openAt(t, ":memory:", WithConnMaxOpen(2))
	first, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer closeOrFail(t, first)
	second, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer closeOrFail(t, second)

	if _, err := first.ExecContext(ctx, "CREATE TABLE only_here (id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := second.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE name = 'only_here'").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("the second connection sees %d tables of the first, want 0", n)
	}
}
