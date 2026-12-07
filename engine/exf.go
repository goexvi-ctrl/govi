package engine

import (
	"os"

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

	name        string // file path, or "" for an unnamed buffer
	modified    bool
	nameChanged bool // :f renamed the buffer; cleared on write (nvi FR_NAMECHANGE)
	tempFile    bool // backed by a throwaway temp file (govi -g, no file); discarded on exit

	// file is the paged-file handle backing the buffer, if any. nil for an
	// in-memory buffer.
	file *os.File

	// scrq lists the screens attached to this file (nvi ep->scrq), so a line
	// insert or delete made through one screen can fix up the others' cursor
	// and top line (nvi scr_update -> vs_change).
	scrq []*screen
}

// newExf returns a file over store with a fresh undo log and mark set.
func newExf(store buffer.LineStore, name string) *exf {
	return &exf{store: store, log: undo.New(store), marks: mark.New(), name: name}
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
// file_m2); :q uses exfSurvivesQuit.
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

// exfSurvivesQuit is exfShared for :q of s: whether s's file stays open in
// another screen once s is closed. govi exits the editor when the last
// displayed screen quits, even with screens in the background, so those count
// only while another screen stays displayed -- otherwise :q would exit and
// lose the changes.
func (e *Engine) exfSurvivesQuit(s *screen) bool {
	return len(e.screens) > 1 && e.exfShared(s)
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
			if x == nil || x.name == "" || x.tempFile || t.comedit {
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
	if !e.exfShared(s) && s.file != nil {
		s.file.Close()
		s.file = nil
	}
	detachExf(s)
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
