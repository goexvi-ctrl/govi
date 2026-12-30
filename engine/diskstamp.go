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
		x.diskNoted = stampOf(fi)
		return fmt.Errorf("%s: file modified more recently than this copy%s", shown, hint)
	}
	return nil
}

// diskChangedMsg tells the user, as they start to edit, what the next write
// would refuse with checkNewer's message.
const diskChangedMsg = "File changed on disk since it was read"

// diskChange returns the status of s's file on disk, and whether an unforced
// write would be refused because of it (checkNewer). There is nothing to
// compare for a buffer with no file of its own, or one renamed by :f.
func (e *Engine) diskChange(s *screen) (diskStamp, bool) {
	if s.name == "" || s.tempFile || s.comedit || s.nameChanged {
		return diskStamp{}, false
	}
	fi, err := os.Stat(e.resolvePath(s.name))
	if err != nil || !s.disk.changedSince(fi) {
		return diskStamp{}, false
	}
	return stampOf(fi), true
}

// noteDiskChange warns, once for each change, that another program changed the
// file since it was read (D597, govi only: nvi says so when :w is refused).
// Input calls it after every event. It looks at the disk once for each run of
// edits, when text input begins or a command changes an unmodified buffer, so
// the user can still :e the file before there is much to lose. While the
// message has no place to go (output waiting for a key, a prompt, a status row
// too short during text input) the check is left for a later event.
func (e *Engine) noteDiskChange() {
	s := e.scr
	x := s.exf
	input := s.mode == ModeInsert || s.mode == ModeReplace
	if !x.modified && !input {
		x.diskChecked = false
		return
	}
	switch {
	case x.diskChecked, e.quit, s.marea != nil, s.exInput != nil, s.subConfirm != nil:
		return
	case input && (s.msg != "" || !e.msgFits(diskChangedMsg)):
		return
	case !input && s.mode != ModeCommand:
		return
	}
	x.diskChecked = true
	now, changed := e.diskChange(s)
	if !changed || now == x.diskNoted {
		return
	}
	x.diskNoted = now
	if input {
		s.msg, s.msgKind = diskChangedMsg, MsgError
		return
	}
	// The command's own message, if any, follows it.
	e.msgQueue = append(e.msgQueue, queuedMsg{text: diskChangedMsg, kind: MsgError})
}
