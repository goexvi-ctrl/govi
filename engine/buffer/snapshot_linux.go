package buffer

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// cloneSnapshot makes a copy-on-write clone of src (the FICLONE ioctl, on
// btrfs, XFS and the like) into a nameless O_TMPFILE file in the first of
// dirs, or of fileDir, the file's own directory, on the same filesystem. An
// O_TMPFILE file never has a name, so trying the file's own directory leaves
// no trace there. It returns nil when no clone can be made.
func cloneSnapshot(src *os.File, dirs []string, fileDir string) *os.File {
	for _, d := range append(dirs, fileDir) {
		t, err := openTmpfile(d)
		if err != nil {
			continue
		}
		err = ficlone(t, src)
		if err == nil {
			return t
		}
		t.Close()
		if !errors.Is(err, unix.EXDEV) {
			return nil // the filesystem cannot clone (ext4, tmpfs, ...)
		}
	}
	return nil
}

func ficlone(dst, src *os.File) error {
	drc, err := dst.SyscallConn()
	if err != nil {
		return err
	}
	srcRC, err := src.SyscallConn()
	if err != nil {
		return err
	}
	var serr, cerr error
	err = drc.Control(func(dfd uintptr) {
		serr = srcRC.Control(func(sfd uintptr) {
			cerr = unix.IoctlFileClone(int(dfd), int(sfd))
		})
	})
	for _, e := range []error{err, serr, cerr} {
		if e != nil {
			return e
		}
	}
	return nil
}

// openTmpfile opens a nameless, private file in dir (O_TMPFILE).
func openTmpfile(dir string) (*os.File, error) {
	fd, err := unix.Open(dir, unix.O_TMPFILE|unix.O_RDWR|unix.O_CLOEXEC, 0600)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: dir, Err: err}
	}
	return os.NewFile(uintptr(fd), dir), nil
}

// createUnlinked creates the unlinked file a copied snapshot is written to:
// an O_TMPFILE file where the filesystem has them, else a temp file whose name
// is removed at once.
func createUnlinked(dir string) (*os.File, error) {
	if t, err := openTmpfile(dir); err == nil {
		return t, nil
	}
	return createTempUnlinked(dir)
}
