package engine

import (
	"os"
)

// What a GUI host asks before it closes a window. The window holds every
// screen of the editor, displayed or in the background, and closing it ends
// them all, so the host cannot go by the active screen alone: :q refuses to
// leave one modified buffer, while a closed window would drop them all.

// UnsavedFile is a file whose text closing the editor would lose.
type UnsavedFile struct {
	Name       string // as given; "" for a buffer with no name
	Temporary  bool   // a throwaway temp buffer (see SetTemporary)
	Background bool   // shown by no displayed screen
}

// loses reports whether closing s would lose text: its buffer is modified,
// its last write failed (mustWrite), or it is a temporary buffer that holds
// something (tempPending). A command-line edit window has no file.
func (e *Engine) loses(s *screen) bool {
	return s != nil && s.exf != nil && !s.comedit && (s.mustWrite() || tempPending(s))
}

// closeOrder lists the screens in the order a close asks about them: the
// active one, the other displayed ones, then the background ones.
func (e *Engine) closeOrder() []*screen {
	out := make([]*screen, 0, 1+len(e.screens)+len(e.bg))
	out = append(out, e.scr)
	out = append(out, e.screens...)
	return append(out, e.bg...)
}

// Unsaved reports whether closing the editor would lose text in any screen,
// displayed or in the background.
func (e *Engine) Unsaved() bool {
	for _, s := range e.closeOrder() {
		if e.loses(s) {
			return true
		}
	}
	return false
}

// CloseCheckBegin starts a walk over the files closing the editor would lose
// text of. CloseCheckNext gives them one at a time.
func (e *Engine) CloseCheckBegin() {
	e.endPaused()
	e.closeAsked = map[*exf]bool{}
	e.closeScr = nil
}

// CloseCheckNext gives the next file closing the editor would lose text of,
// each file once however many screens show it, or false when there are no
// more. A file some displayed screen shows becomes the active screen, so the
// user sees what is being asked about; a background screen stays where it
// is. CloseCheckSave writes the file given last.
func (e *Engine) CloseCheckNext() (UnsavedFile, bool) {
	if e.closeAsked == nil {
		e.CloseCheckBegin()
	}
	for _, s := range e.closeOrder() {
		if !e.loses(s) || e.closeAsked[s.exf] {
			continue
		}
		e.closeAsked[s.exf] = true
		e.closeScr = s
		i := -1
		for j, t := range e.screens {
			if t == s {
				i = j
				break
			}
		}
		if i >= 0 {
			e.FocusPane(i)
		}
		return UnsavedFile{Name: s.name, Temporary: s.tempFile, Background: i < 0}, true
	}
	e.closeAsked, e.closeScr = nil, nil
	return UnsavedFile{}, false
}

// CloseCheckSave writes the file CloseCheckNext gave last: to its own name
// when path is empty (Save), else to path, which becomes its name (SaveAs).
func (e *Engine) CloseCheckSave(path string) error {
	e.endPaused()
	s := e.closeScr
	if s == nil || s.exf == nil {
		return errNoCloseFile
	}
	// A background screen is written in place: bringing it forward would
	// put the active screen, and whatever it is in the middle of, away.
	old := e.scr
	e.scr = s
	defer func() { e.scr = old }()
	if trimExBlanks(path) == "" {
		return e.Save("")
	}
	return e.SaveAs(path)
}

// FilePath is the file the active screen edits, as an absolute path, or ""
// for a buffer with no name. A command-line edit window answers for the
// screen it was opened from.
func (e *Engine) FilePath() string {
	s := e.scr
	if s.comedit && s.ccl.parent != nil {
		s = s.ccl.parent
	}
	if s.name == "" {
		return ""
	}
	return e.canonicalPath(s.name)
}

// HasFile reports whether some screen, displayed or in the background, edits
// the file at path: the same file on disk, or the same name when there is
// none yet. With pending, a file still to come in a screen's argument list
// (:n will reach it) counts too.
func (e *Engine) HasFile(path string, pending bool) bool {
	all := e.closeOrder()
	if e.fileScreen(path, all) != nil {
		return true
	}
	if !pending {
		return false
	}
	for _, s := range all {
		if s == nil || s.argIdx+1 >= len(s.argv) {
			continue
		}
		for _, name := range s.argv[s.argIdx+1:] {
			if e.sameFile(path, name) {
				return true
			}
		}
	}
	return false
}

// ShowFile makes a displayed screen that edits the file at path the active
// screen, if one does and is not active already. A file only a background
// screen shows stays there.
func (e *Engine) ShowFile(path string) {
	e.endPaused()
	if e.fileScreen(path, []*screen{e.scr}) != nil {
		return
	}
	if s := e.fileScreen(path, e.screens); s != nil {
		for i, t := range e.screens {
			if t == s {
				e.FocusPane(i)
				return
			}
		}
	}
}

// fileScreen returns the first of the screens that edits the file at path
// (see HasFile), or nil.
func (e *Engine) fileScreen(path string, screens []*screen) *screen {
	if path == "" {
		return nil
	}
	for _, s := range screens {
		if s == nil || s.exf == nil || s.comedit || s.name == "" {
			continue
		}
		if e.sameFile(path, s.name) {
			return s
		}
	}
	return nil
}

// sameFile reports whether the names a and b are one file: the same file on
// disk, or, when one of them does not exist, the same path.
func (e *Engine) sameFile(a, b string) bool {
	a, b = e.canonicalPath(a), e.canonicalPath(b)
	if a == b {
		return true
	}
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	bi, err := os.Stat(b)
	return err == nil && os.SameFile(ai, bi)
}
