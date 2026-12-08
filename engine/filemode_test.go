//go:build unix

package engine

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// withUmask runs f with the process umask set to mask, restoring the old one.
// No engine test runs in parallel, so the change is not seen elsewhere.
func withUmask(t *testing.T, mask int, f func()) {
	t.Helper()
	old := syscall.Umask(mask)
	defer syscall.Umask(old)
	f()
}

func fileMode(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

// D252: a write that creates a file makes it 0666 less the umask, as nvi's
// open(2) with 0666 in common/exf.c:file_write does -- for :w new, for a
// partial-range :w new, and for :w>> new.
func TestWriteNewFileModeFollowsUmask(t *testing.T) {
	cases := []struct {
		mask int
		want os.FileMode
	}{
		{0o022, 0o644},
		{0o002, 0o664},
		{0o077, 0o600},
	}
	cmds := []struct{ name, cmd string }{
		{"w", "w "},
		{"range-w", "1w "},
		{"append-w", "w>> "},
	}
	for _, c := range cases {
		for _, cmd := range cmds {
			dir := t.TempDir()
			path := filepath.Join(dir, "new.txt")
			e, _, _ := newTestEngine(t, "a\nb\n")
			withUmask(t, c.mask, func() {
				if err := e.exExecute(cmd.cmd + path); err != nil {
					t.Fatalf("%s at umask %03o: %v", cmd.name, c.mask, err)
				}
			})
			if got := fileMode(t, path); got != c.want {
				t.Errorf("%s at umask %03o: mode %04o, want %04o", cmd.name, c.mask, got, c.want)
			}
		}
	}
}

// Overwriting an existing file keeps its mode whatever the umask is.
func TestWriteExistingFileKeepsMode(t *testing.T) {
	for _, cmd := range []string{"w! ", "1w! ", "w>> "} {
		dir := t.TempDir()
		path := filepath.Join(dir, "old.txt")
		if err := os.WriteFile(path, []byte("old\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0o640); err != nil {
			t.Fatal(err)
		}
		e, _, _ := newTestEngine(t, "a\nb\n")
		withUmask(t, 0o022, func() {
			if err := e.exExecute(cmd + path); err != nil {
				t.Fatalf("%q: %v", cmd, err)
			}
		})
		if got := fileMode(t, path); got != 0o640 {
			t.Errorf("%q: mode %04o, want 0640", cmd, got)
		}
	}
}

// The in-place fallback (iOS security-scoped directories) creates a missing
// file with 0666 less the umask too.
func TestWriteInPlaceNewFileModeFollowsUmask(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "new.txt")
	e, _, _ := newTestEngine(t, "a\n")
	withUmask(t, 0o002, func() {
		if _, _, err := e.writeLinesInPlace(path, 1, 1); err != nil {
			t.Fatal(err)
		}
	})
	if got := fileMode(t, path); got != 0o664 {
		t.Errorf("mode %04o, want 0664", got)
	}
}
