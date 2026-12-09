package engine

import (
	"fmt"
	"os"
	"time"
)

// diskStamp is what the editor last knew of its file on disk: nvi's EXF
// mtime, mdev and minode, with F_DEVSET (common/exf.c). It is taken when the
// file is read in (file_init) and again after every write of the file under
// its own name (file_write), and an unforced write of the file is refused when
// the file on disk no longer matches it: another program changed or replaced
// the file since, and writing would silently undo that change.
type diskStamp struct {
	devSet   bool // dev and ino are known (the file existed when stamped)
	dev, ino uint64
	mtime    time.Time
}

// stampOf is the stamp of a file whose status is fi. A file that does not
// exist gets the current time and no device or inode, as nvi's file_init
// gives a new file (time(&ep->mtime)).
func stampOf(fi os.FileInfo) diskStamp {
	if fi == nil {
		return diskStamp{mtime: time.Now()}
	}
	st := diskStamp{mtime: fi.ModTime()}
	st.dev, st.ino, st.devSet = devIno(fi)
	return st
}

// stampPath is the stamp of the file at resolved now.
func stampPath(resolved string) diskStamp {
	if resolved == "" {
		return stampOf(nil)
	}
	fi, err := os.Stat(resolved)
	if err != nil {
		return stampOf(nil)
	}
	return stampOf(fi)
}

// changedSince reports whether fi, the file on disk, is not the file st
// describes: another device or inode (when known), or another modification
// time (nvi file_write). The time is compared to the nanosecond, as nvi2 does
// with st_mtim; nvi 1.81 compares whole seconds and so misses a change made in
// the same second as its own read or write.
func (st diskStamp) changedSince(fi os.FileInfo) bool {
	if st.devSet {
		if dev, ino, ok := devIno(fi); ok && (dev != st.dev || ino != st.ino) {
			return true
		}
	}
	return !fi.ModTime().Equal(st.mtime)
}

// checkNewer is nvi's last test before a write (common/exf.c file_write):
// writing the buffer's own file (noname), not forced and not appending, is
// refused when the file exists and changed on disk since it was last read or
// written. hint is ex's "; use ! to override" (FS_POSSIBLE), or "" where no
// ! form exists (ZZ, the autowrite of :stop and :!).
func (e *Engine) checkNewer(x *exf, resolved, shown, hint string) error {
	fi, err := os.Stat(resolved)
	if err != nil {
		return nil // a new file: nothing to overwrite
	}
	if x.disk.changedSince(fi) {
		return fmt.Errorf("%s: file modified more recently than this copy%s", shown, hint)
	}
	return nil
}
