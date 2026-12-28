package main

// #include <stdlib.h>
import "C"

import (
	"sync"

	"govi/engine"
)

// Session handoff. The terminal editor's :gui writes its live session -- every
// buffer's text including unwritten changes, cursors, undo history, marks,
// registers and the colon history -- to a session file and asks the host to
// launch GoVi.app on it. The host opens one editor per session buffer (the
// files are listed in the launch payload, in buffer order) and calls
// GoviLoadSession on each with that buffer's index.
//
// The file is parsed once and cached: every tab of one handoff reads the same
// file, which may hold a large modified buffer.

var sessCache struct {
	mu   sync.Mutex
	path string
	sess *engine.Session
}

func loadSession(path string) (*engine.Session, error) {
	sessCache.mu.Lock()
	defer sessCache.mu.Unlock()
	if sessCache.sess != nil && sessCache.path == path {
		return sessCache.sess, nil
	}
	s, err := engine.ReadSession(path)
	if err != nil {
		return nil, err
	}
	sessCache.path, sessCache.sess = path, s
	return s, nil
}

// GoviLoadSession restores buffer index of the session file at path into
// editor h, which the host has already started on that buffer's file. A
// modified buffer replaces the file's contents with the session's unwritten
// text and stays marked modified, so the file on disk is untouched until the
// user writes it. Returns 1 on success, 0 if the session cannot be read or the
// index is out of range.
//
//export GoviLoadSession
func GoviLoadSession(h C.longlong, path *C.char, index C.int) C.int {
	in := get(h)
	if in == nil {
		return 0
	}
	s, err := loadSession(C.GoString(path))
	if err != nil {
		return 0
	}
	if !in.command(func() { err = in.eng.ApplySession(s, int(index)) }) || err != nil {
		return 0
	}
	return 1
}

// GoviSessionModified reports whether buffer index of the session file at path
// has unwritten changes: text that exists nowhere but in the session, so the
// host must open a tab for it even when the file is open in one already.
//
//export GoviSessionModified
func GoviSessionModified(path *C.char, index C.int) C.int {
	s, err := loadSession(C.GoString(path))
	if err != nil || index < 0 || int(index) >= len(s.Buffers) {
		return 0
	}
	return boolToC(s.Buffers[index].Modified)
}

// GoviReleaseSession drops the cached parse of the session file at path. The
// host calls it once every tab of a handoff has been loaded, so a session that
// carried a large buffer is not held for the life of the app.
//
//export GoviReleaseSession
func GoviReleaseSession(path *C.char) {
	sessCache.mu.Lock()
	defer sessCache.mu.Unlock()
	if sessCache.path == C.GoString(path) {
		sessCache.path, sessCache.sess = "", nil
	}
}
