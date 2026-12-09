package buffer

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// The clone holds the file's bytes, is readable whatever the file's mode, and
// leaves nothing in the directory it was made in.
func TestCloneInto(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.txt")
	text := snapLines(100)
	if err := os.WriteFile(path, []byte(text), 0o400); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	dir := t.TempDir()
	c, err := cloneInto(f, dir)
	if errors.Is(err, unix.ENOTSUP) {
		t.Skip("this volume cannot clone")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	emptyDir(t, dir)
	b, err := io.ReadAll(c)
	if err != nil || string(b) != text {
		t.Fatalf("clone = %d bytes, %v; want the file's %d", len(b), err, len(text))
	}
	// The clone is the snapshot NewPagedFile takes here.
	c2 := cloneSnapshot(f, []string{dir}, filepath.Dir(path))
	if c2 == nil {
		t.Fatal("cloneSnapshot made no clone where cloneInto could")
	}
	c2.Close()
	emptyDir(t, dir)
}
