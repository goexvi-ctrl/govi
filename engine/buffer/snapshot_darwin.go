package buffer

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// cloneSnapshot makes a copy-on-write clone of src (fclonefileat(2)) in the
// first of dirs on the same volume, or in fileDir, the file's own directory,
// when every one of dirs is on another volume. It returns nil when no clone
// can be made (a volume that is not APFS, or no directory that takes one).
// This file also builds for ios, which shares darwin's system calls.
func cloneSnapshot(src *os.File, dirs []string, fileDir string) *os.File {
	cross := false
	for _, d := range dirs {
		c, err := cloneInto(src, d)
		if err == nil {
			return c
		}
		switch {
		case errors.Is(err, unix.EXDEV):
			cross = true
		case errors.Is(err, unix.ENOTSUP):
			return nil // the file's volume cannot clone
		}
	}
	if cross {
		if c, err := cloneInto(src, fileDir); err == nil {
			return c
		}
	}
	return nil
}

// cloneInto clones src into a new private directory under dir, opens the
// clone and removes both names, so the clone lives only as long as the
// returned descriptor. The private (0700) directory keeps the clone, which
// starts with the source's mode, out of anyone else's reach for the moment
// it has a name.
func cloneInto(src *os.File, dir string) (*os.File, error) {
	tdir, err := os.MkdirTemp(dir, "vi.snap.")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tdir)
	name := filepath.Join(tdir, "f")
	rc, err := src.SyscallConn()
	if err != nil {
		return nil, err
	}
	var cerr error
	if err := rc.Control(func(fd uintptr) {
		cerr = unix.Fclonefileat(int(fd), unix.AT_FDCWD, name, 0)
	}); err != nil {
		return nil, err
	}
	if cerr != nil {
		return nil, cerr
	}
	defer os.Remove(name)
	// The clone has the source's mode, which may not let its new owner
	// (this process) read it.
	if err := os.Chmod(name, 0600); err != nil {
		return nil, err
	}
	return os.Open(name)
}

// createUnlinked creates the unlinked file a copied snapshot is written to.
func createUnlinked(dir string) (*os.File, error) { return createTempUnlinked(dir) }
