package buffer

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// A file being edited is read through a private snapshot of it, taken when it
// is opened, never through the file itself. nvi reads the whole file into its
// database at open (common/vi_db1.c, R_SNAPSHOT), so nothing that happens to
// the file afterwards changes the buffer: another program rewriting it in
// place (O_TRUNC: a shell redirection, a log rotation by copytruncate, an
// editor in another terminal), or govi's own write, which goes into the file
// itself (engine writeLines). Reading the file itself on demand would turn such
// a rewrite into blank or shifted buffer lines, and the next :w would save
// the damage.
//
// The snapshot is, in order of preference:
//
//   1. a copy-on-write clone (clonefile(2) on APFS, FICLONE on Linux), which
//      costs no copying and no disk space until the file is changed, so a
//      large file opens as fast as before;
//   2. a copy written while the line index is built (the scan reads every
//      byte anyway), in the first of the given directories that takes it;
//   3. a copy in memory, for a file of at most snapMemLimit bytes, when no
//      directory takes one.
//
// Every snapshot file is unlinked as soon as it is open, so nothing is left
// on disk when the editor exits or crashes: the space comes back when the
// descriptor is closed.

// snapMemLimit is the largest file held in memory when no directory can take
// a snapshot file. A variable so tests can lower it.
var snapMemLimit int64 = 256 << 20

// noClone turns the clone off, so tests can exercise the copies.
var noClone = false

// SnapshotError reports that no private copy of a file could be made: no
// directory took a snapshot file and the file is too large to hold in memory.
type SnapshotError struct{ Err error }

func (e *SnapshotError) Error() string { return "unable to create temporary file: " + e.Err.Error() }
func (e *SnapshotError) Unwrap() error { return e.Err }

// snapshot is an opened file: its line index over a private copy of its
// bytes, the closer that releases the copy, and the file's status as it was
// when the copy was made.
type snapshot struct {
	orig   *original
	closer io.Closer
	fi     os.FileInfo
}

type nopCloser struct{}

func (nopCloser) Close() error { return nil }

// OpenNonblock opens path for reading as nvi opens the file it edits
// (common/vi_db1.c, O_NONBLOCK): a FIFO with no writer, or a serial line with
// no carrier, does not make the open wait.
func OpenNonblock(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}

// openSnapshot opens path and makes its private snapshot, trying the
// directories in dirs in order (see above). The file's status is taken before
// its bytes are copied, so a change made while the copy is taken makes the
// file newer than the status, and nvi's write test then refuses an unforced
// write over it.
func openSnapshot(path string, dirs []string) (*snapshot, error) {
	f, err := OpenNonblock(path)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		// A device or FIFO has no contents to copy, whatever its status
		// says of what waits in it (nvi reads none either); keep the handle
		// for the store as before.
		o, err := newOriginal(&fileAt{f: f, size: 0}, nil)
		if err != nil {
			f.Close()
			return nil, err
		}
		return &snapshot{orig: o, closer: f, fi: fi}, nil
	}
	dirs = snapshotDirs(dirs)

	var c *os.File
	if !noClone {
		c = cloneSnapshot(f, dirs, filepath.Dir(path))
	}
	if c != nil {
		f.Close()
		cfi, err := c.Stat()
		if err != nil {
			c.Close()
			return nil, err
		}
		o, err := newOriginal(&fileAt{f: c, size: cfi.Size()}, nil)
		if err != nil {
			c.Close()
			return nil, err
		}
		return &snapshot{orig: o, closer: c, fi: fi}, nil
	}

	var lastErr error
	for _, d := range dirs {
		t, err := createUnlinked(d)
		if err != nil {
			lastErr = err
			continue
		}
		o, err := newOriginal(&fileAt{f: f, size: fi.Size()}, t)
		if err != nil {
			t.Close()
			var te teeError
			if errors.As(err, &te) {
				lastErr = te.err // this directory is full: try the next
				continue
			}
			f.Close()
			return nil, err
		}
		f.Close()
		o.src = &fileAt{f: t, size: o.size}
		return &snapshot{orig: o, closer: t, fi: fi}, nil
	}

	if fi.Size() > snapMemLimit {
		f.Close()
		if lastErr == nil {
			lastErr = errors.New("no directory for a snapshot")
		}
		return nil, &SnapshotError{Err: lastErr}
	}
	var buf bytes.Buffer
	buf.Grow(int(fi.Size()))
	o, err := newOriginal(&fileAt{f: f, size: fi.Size()}, &buf)
	f.Close()
	if err != nil {
		return nil, err
	}
	o.src = bytesAt(buf.Bytes())
	return &snapshot{orig: o, closer: nopCloser{}, fi: fi}, nil
}

// snapshotDirs drops empty and repeated directories, keeping the order.
func snapshotDirs(dirs []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, d := range dirs {
		if d == "" {
			continue
		}
		c := filepath.Clean(d)
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// createTempUnlinked creates a private (0600) file in dir and removes its
// name at once, so it lives only as long as the returned descriptor.
func createTempUnlinked(dir string) (*os.File, error) {
	t, err := os.CreateTemp(dir, "vi.snap.")
	if err != nil {
		return nil, err
	}
	if err := os.Remove(t.Name()); err != nil {
		t.Close()
		os.Remove(t.Name())
		return nil, err
	}
	return t, nil
}
