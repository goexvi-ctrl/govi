package main

import "C"

import (
	"govi/engine"
)

// What the host asks before it closes a window or tab. A tab holds every
// screen of its editor, displayed or in the background, and closing it ends
// them all, so the host walks the files it would lose text of
// (engine.CloseCheckNext) instead of going by the active screen alone.

// GoviUnsaved reports whether closing the editor would lose text in any of
// its screens, displayed or in the background: a modified buffer, a failed
// write, or a temporary buffer that holds something. While a command runs it
// says it would, as GoviModified does.
//
//export GoviUnsaved
func GoviUnsaved(h C.longlong) C.int {
	in := get(h)
	if in == nil {
		return 0
	}
	return query(in, C.int(1), func() C.int { return boolToC(in.eng.Unsaved()) })
}

// GoviCloseCheckBegin starts a walk over the files closing the editor would
// lose text of.
//
//export GoviCloseCheckBegin
func GoviCloseCheckBegin(h C.longlong) {
	if in := get(h); in != nil {
		in.command(in.eng.CloseCheckBegin)
	}
}

// GoviCloseCheckNext moves the walk to the next such file and returns 1, or
// returns 0 when there are no more. While a command runs it returns -1: the
// walk has not moved, and the host must not take that for "nothing left to
// ask about" and close. A file shown by a displayed screen becomes the
// active screen, so the host recomposes before it asks. GoviCloseCheckName
// and GoviCloseCheckKind describe the file; GoviCloseCheckSave writes it.
//
//export GoviCloseCheckNext
func GoviCloseCheckNext(h C.longlong) C.int {
	in := get(h)
	if in == nil {
		return 0
	}
	var f engine.UnsavedFile
	var ok bool
	if !in.command(func() { f, ok = in.eng.CloseCheckNext() }) {
		return -1
	}
	if !ok {
		return 0
	}
	in.mu.Lock()
	in.closeFile = f
	in.mu.Unlock()
	return 1
}

// GoviCloseCheckName returns the name, as given, of the file the walk is at
// (malloc'd; caller frees). Empty for a buffer with no name.
//
//export GoviCloseCheckName
func GoviCloseCheckName(h C.longlong) *C.char {
	in := get(h)
	if in == nil {
		return C.CString("")
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	return C.CString(in.closeFile.Name)
}

// GoviCloseCheckKind describes the file the walk is at: bit 1 is set for a
// temporary buffer (GoviIsTemporary), bit 2 for a file only a background
// screen shows.
//
//export GoviCloseCheckKind
func GoviCloseCheckKind(h C.longlong) C.int {
	in := get(h)
	if in == nil {
		return 0
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	return boolToC(in.closeFile.Temporary) | boolToC(in.closeFile.Background)<<1
}

// GoviCloseCheckSave writes the file the walk is at: to its own name when
// path is NULL or empty (as GoviSave), else to path, which becomes its name
// (as GoviSaveAs). Returns 0 on success, 1 on error; GoviSaveError says why.
//
//export GoviCloseCheckSave
func GoviCloseCheckSave(h C.longlong, path *C.char) C.int {
	in := get(h)
	if in == nil {
		return 1
	}
	p := cString(path)
	var err error
	ran := in.command(func() { err = in.eng.CloseCheckSave(p) })
	return in.saved(ran, err)
}

// saved records how a save went for GoviSaveError and returns what the save
// exports return: 0 on success, 1 on error. ran is false when the save was
// refused because a command is running.
func (in *instance) saved(ran bool, err error) C.int {
	msg := ""
	switch {
	case !ran:
		msg = "A command is running"
	case err != nil:
		msg = err.Error()
	}
	in.mu.Lock()
	in.saveErr = msg
	in.mu.Unlock()
	if msg != "" {
		return 1
	}
	return 0
}

// GoviSaveError returns why the last GoviSave, GoviSaveAs or
// GoviCloseCheckSave failed, in the editor's words ("Read-only file, not
// written; use ! to override"), or "" if it did not (malloc'd; caller
// frees).
//
//export GoviSaveError
func GoviSaveError(h C.longlong) *C.char {
	in := get(h)
	if in == nil {
		return C.CString("")
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	return C.CString(in.saveErr)
}

// GoviFilePath returns the file the active screen edits, as an absolute
// path, or "" for a buffer with no name (malloc'd; caller frees). It follows
// :e, :n, :f and a switch of screens, so the host can name the tab after
// what is in it.
//
//export GoviFilePath
func GoviFilePath(h C.longlong) *C.char {
	if in := get(h); in != nil {
		return C.CString(remembered(in, "filepath", "", in.eng.FilePath))
	}
	return C.CString("")
}

// GoviHasFile reports whether some screen of the editor, displayed or in the
// background, edits the file at path. With pending non-zero a file still to
// come in a screen's argument list counts too. While a command runs it
// answers -1: the host goes by what it knew.
//
//export GoviHasFile
func GoviHasFile(h C.longlong, path *C.char, pending C.int) C.int {
	in := get(h)
	if in == nil {
		return 0
	}
	p := cString(path)
	return query(in, C.int(-1), func() C.int { return boolToC(in.eng.HasFile(p, pending != 0)) })
}

// GoviShowFile makes a displayed screen that edits the file at path the
// active screen, when the file is open in a split that is not the active
// one. The host calls it as it brings forward the tab a file is already open
// in, instead of opening the file again.
//
//export GoviShowFile
func GoviShowFile(h C.longlong, path *C.char) {
	if in := get(h); in != nil {
		p := cString(path)
		in.command(func() { in.eng.ShowFile(p) })
	}
}
