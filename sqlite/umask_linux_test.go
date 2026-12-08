//go:build linux

package sqlite

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestCreatedFileHonoursUmask(t *testing.T) {
	old := syscall.Umask(0o002)
	t.Cleanup(func() { syscall.Umask(old) })

	path := filepath.Join(t.TempDir(), "a.db")
	openAt(t, path)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o020 == 0 {
		t.Errorf("mode %v is not group-writable under umask 002", info.Mode().Perm())
	}
}
