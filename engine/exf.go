package engine

import (
	"io"
	"os"
	"time"

	"govi/engine/buffer"
	"govi/engine/mark"
	"govi/engine/undo"
)

// exf is the file being edited, shared by every screen that shows it. It
// corresponds to nvi's EXF (common/exf.h): the text, its undo log, its marks
// and its modified state belong to the file, not to a screen, so two screens on
// the same file (:E/:vs with no name, or any file already open in another
// screen) see one buffer -- an edit in one appears in the other and a :w from
// either writes the same text. The cursor, viewport and options stay
// per-screen. A screen embeds *exf, so s.store, s.log, s.modified, ... resolve
// to the shared file state.
type exf struct {
	store buffer.LineStore
	log   *undo.Log
	marks *mark.Set

	name     string // file path, or "" for an unnamed buffer
	modified bool
	// mutSeq advances on every line mutation (set, insert, append, delete,
	// touch) on this file; ackedMutSeq records the value last handled by
	// endChange, so endChange knows whether a line actually changed even
	// across nested brackets or a :w inside a :g.
	mutSeq      uint64
	ackedMutSeq uint64
	// undone is the direction of the last undo step on this file (nvi
	// ep->lundo and F_UNDO; D616). A literal 'u' toggles it and takes one
	// step, while a '.' that immediately follows a 'u' (screen.uCcnt) takes
	// another step in the same direction: uuu... toggles undo and redo, and u
	// then . . walks one way until another 'u' flips it. It is true after an
	// undo, and false after a redo, any change, and in a file just read in,
	// so that the next 'u' undoes.
	undone      bool
	nameChanged bool // :f renamed the buffer; cleared on write (nvi FR_NAMECHANGE)
	// newFile: the file did not exist when it was read in (nvi FR_NEWFILE,
	// common/exf.c file_init). The next status line shown says "new file"
	// instead of "modified" or "unmodified" and clears it (msgq_status); a
	// write does not.
	newFile  bool
	tempFile bool // backed by a throwaway temp file (govi -g, no file); discarded on exit
	// tmpPath is the temporary file behind a buffer the engine itself opened
	// with no file name (:E, a startup :e), removed when the last screen leaves the
	// buffer (releaseExf) or the engine closes. The host's own, of a start
	// with no file, is the host's to remove.
	tmpPath string

	// file releases the private snapshot of the file that backs a paged
	// buffer (buffer.NewPagedFile), if any. nil for an in-memory buffer.
	file io.Closer

	// disk is what was last known of the file on disk, for the "file
	// modified more recently than this copy" test of a write (nvi EXF
	// mtime, mdev, minode).
	disk diskStamp
	// diskChecked is set once the file on disk has been compared with disk
	// for the edit under way, and diskNoted is the changed file the user has
	// been told of (noteDiskChange).
	diskChecked bool
	diskNoted   diskStamp

	// Recovery and lock state belong to the file, as in nvi's EXF
	// (ep->rcv_path, F_RCV_ON, ep->fd): each file open in some screen has
	// its own recovery file and its own advisory lock, kept while any
	// screen shows the file and given up when the last one leaves it
	// (releaseExf, nvi file_end).
	recoverPath  string    // this file's recovery file, "" if none yet
	recoverF     *os.File  // fd holding the lock that marks recoverPath as live (nvi ep->rcv_fd)
	recoverSync  time.Time // last time the recovery file was written
	recoverDirty bool      // changes exist that the recovery file lacks
	recoverEarly bool      // the recovery file was made before the first change was done
	lockF        *os.File  // dedicated fd holding the advisory edit lock (nvi ep->fd)
	lockPath     string    // path lockF was taken on, so a failed :gui can retake it
	lockedOut    bool      // another editor held the lock when it was last tried

	// recoverOff is set when a recovery file could not be written, or the
	// recovery directory could not be used when the file was opened:
	// recovery is turned off for this file for good, as nvi leaves
	// F_RCV_ON clear (common/recover.c rcv_tmp, rcv_init, rcv_sync). Only
	// a new edit of the file (a new exf) turns it on again; :w does not.
	recoverOff bool
	// recoverChk is set once this file has been through the open-time
	// recovery check (armRecovery, nvi rcv_tmp). A screen that shares the
	// file does not check again.
	recoverChk bool

	// writeFailed is the name, as given, of the file whose write last
	// failed, "" when none has since the whole buffer was last written
	// (D523, govi only: nvi lets :q leave the buffer after a failed write
	// of an unmodified buffer, and the text the file was to hold with it).
	// While it is set the commands that leave a modified buffer refuse to
	// leave this one without ! (mustWrite, leaveErr).
	writeFailed string
	// keptCopies are the safety copies of failed writes, kept for vi -r
	// (keepCopy, D522).
	keptCopies []keptCopy

	// scrq lists the screens attached to this file (nvi ep->scrq), so a line
	// insert or delete made through one screen can fix up the others' cursor
	// and top line (nvi scr_update -> vs_change).
	scrq []*screen
}

// newExf returns a file over store with a fresh undo log and mark set.
func newExf(store buffer.LineStore, name string) *exf {
	return &exf{store: store, log: undo.New(store), marks: mark.New(), name: name, disk: stampOf(nil)}
}

// attachExf makes s a view of x, detaching it from its previous file.
func attachExf(s *screen, x *exf) {
	if s.exf == x {
		return
	}
	detachExf(s)
	s.exf = x
	x.scrq = append(x.scrq, s)
	s.dlReady = false // the display memo is keyed on the old log's generation
}

// detachExf removes s from its file's screen list. The file itself lives on in
// any other screen still attached to it.
func detachExf(s *screen) {
	x := s.exf
	if x == nil {
		return
	}
	for i, t := range x.scrq {
		if t == s {
			x.scrq = append(x.scrq[:i:i], x.scrq[i+1:]...)
			break
		}
	}
}

// exfShared reports whether a screen other than s -- displayed or in the
// background -- shows s's file (nvi ep->refcnt > 1). The modified-buffer
// checks of :e and the file-switching commands are skipped then, because the
// changes stay reachable through the other screen (common/exf.c file_m1,
// file_m2).
func (e *Engine) exfShared(s *screen) bool {
	if s == nil || s.exf == nil {
		return false
	}
	for _, list := range [][]*screen{e.screens, e.bg} {
		for _, t := range list {
			if t != s && t.exf == s.exf {
				return true
			}
		}
	}
	return false
}

// findExf returns the file already open in some screen (displayed or in the
// background) whose on-disk file is resolved, for s to share instead of
// reading it again (common/exf.c file_init: same st_dev/st_ino). s's own file
// qualifies only when another screen shares it too: re-editing a file only s
// holds re-reads it from disk.
func (e *Engine) findExf(s *screen, resolved string) *exf {
	fi, err := os.Stat(resolved)
	if err != nil {
		return nil
	}
	for _, list := range [][]*screen{e.screens, e.bg} {
		for _, t := range list {
			x := t.exf
			if x == nil || x.name == "" || t.comedit {
				continue
			}
			if x == s.exf && !e.exfShared(s) {
				continue
			}
			ti, err := os.Stat(e.canonicalPath(x.name))
			if err == nil && os.SameFile(fi, ti) {
				return x
			}
		}
	}
	return nil
}

// releaseExf drops s's hold on its file: the backing file handle is closed
// when no other screen shows the file any more.
func (e *Engine) releaseExf(s *screen) {
	if s.exf == nil {
		return
	}
	if !e.exfShared(s) {
		// nvi file_end saves the cursor only when the last screen leaves
		// the file (it returns early while ep->refcnt > 1), and only then
		// deletes the file's recovery files and closes its lock fd.
		e.noteFilePos(s)
		if s.file != nil {
			s.file.Close()
			s.file = nil
		}
		s.exf.removeRecovery()
		s.exf.releaseLock()
		s.exf.removeTemp()
	}
	detachExf(s)
}

// removeTemp deletes the temporary file the engine made for x (nvi file_end:
// unlink(frp->tname)).
func (x *exf) removeTemp() {
	if x.tmpPath != "" {
		os.Remove(x.tmpPath)
		x.tmpPath = ""
	}
}

// eachExf calls f once for every file shown by some screen, displayed or in
// the background.
func (e *Engine) eachExf(f func(x *exf)) {
	seen := map[*exf]bool{}
	for _, list := range [][]*screen{e.screens, e.bg} {
		for _, t := range list {
			if x := t.exf; x != nil && !seen[x] {
				seen[x] = true
				f(x)
			}
		}
	}
}

// noteFilePos records s's cursor as its file's last position (nvi file_end:
// frp->lno, frp->cno, FR_CURSORSET).
func (e *Engine) noteFilePos(s *screen) {
	if s.name == "" || s.tempFile || s.comedit {
		return
	}
	if e.filePos == nil {
		e.filePos = make(map[string]Pos)
	}
	e.filePos[s.name] = s.cursor
}

// restoreFilePos puts s's cursor back where it was when its file was last
// left, as nvi's common/exf.c file_cinit does for a file with FR_CURSORSET:
// the remembered line and column, centered on the screen; a line that no
// longer exists gives line 1, column 0, and a column past the end of the line
// gives the first nonblank. It reports whether a position was remembered.
func (e *Engine) restoreFilePos(s *screen) bool {
	if s.name == "" || s.tempFile || s.comedit {
		return false
	}
	p, ok := e.filePos[s.name]
	if !ok {
		return false
	}
	s.centerNext = true
	if p.Line < 1 || p.Line > s.store.Lines() {
		s.cursor = Pos{Line: 1, Col: 0}
		return true
	}
	s.cursor = p
	if p.Col > s.lineLen(p.Line) {
		s.cursor.Col = s.nviNonblank(p.Line)
	}
	s.clampCursor()
	s.desiredCol = s.displayCursorColOf(s.cursor.Line, s.cursor.Col) // sp->rcm
	s.desiredEOL = false
	return true
}

// linesChanged fixes up the cursor and top line of the other screens showing
// s's file after a line was inserted (n=1) or deleted (n=-1) at lno, as nvi's
// scr_update/vs_change (common/vi_db.c, vi/vs_smap.c) does: a change above a
// screen's map shifts the map and the cursor with it; a change inside the map
// shifts the cursor when it lies below the changed line.
func (s *screen) linesChanged(lno int64, n int64) {
	if s.exf == nil || len(s.scrq) < 2 {
		return
	}
	// vs_change: inserting the first line of an empty file is a reset of the
	// phantom empty line, not an insertion.
	if n > 0 && lno == 1 && s.store.Lines() < 2 {
		return
	}
	for _, t := range s.scrq {
		if t == s {
			continue
		}
		if lno < t.top {
			t.top += n
			if t.top < 1 {
				t.top = 1
			}
			if t.cursor.Line >= lno {
				t.cursor.Line += n
			}
		} else if t.cursor.Line > lno {
			t.cursor.Line += n
		}
		if t.cursor.Line < 1 {
			t.cursor.Line = 1
		}
	}
}
