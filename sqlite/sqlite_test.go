package sqlite

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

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
	t.Cleanup(func() { _ = db.Close() })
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
	defer func() { _ = c1.Close() }()
	c2, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c2.Close() }()
	c3, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c3.Close() }()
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
	t.Cleanup(func() { _ = tx1.Rollback() })
	tx2, err := db.BeginTx(ctx, nil)
	if err == nil {
		_ = tx2.Rollback()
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
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Ping(); err != nil {
		t.Fatal(err)
	}
	var v string
	if err := db.QueryRow("PRAGMA foreign_keys").Scan(&v); err != nil || v != "1" {
		t.Errorf("foreign_keys = %q, err %v, want 1", v, err)
	}
}

func TestPathSpecialChars(t *testing.T) {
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
	}
	for name, opt := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "a.db")
			if db, err := NewDB(context.Background(), path, opt); err == nil {
				_ = db.Close()
				t.Fatal("NewDB accepted an invalid value")
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Errorf("file created despite invalid option (stat err %v)", err)
			}
		})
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
