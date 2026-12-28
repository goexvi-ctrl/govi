package engine

import (
	"fmt"
	"os"
	"strings"
)

// :gui -- hand the live session to a graphical editor.
//
// The point is to switch editors without losing anything and without touching
// the file on disk: the whole session (buffer text including unwritten changes,
// cursor, undo history, marks, registers, colon history, the file list) is
// written to a session file (engine/session.go) and the host launches the GUI
// on it. The terminal session then exits -- the changes now belong to the GUI,
// so keeping a second editor on them would just invite two editors racing to
// write the same file.

// GUIHandoffFunc launches the host's graphical editor on a session file written
// by :gui. It returns once the GUI has been asked to take the session over (it
// does not wait for the user to finish editing). A nil hook means this host has
// no graphical editor to hand off to, and :gui reports that.
//
// window says where the session goes, one of guiWindows, or "" for a plain
// :gui: the GUI's own setting decides.
type GUIHandoffFunc func(sessionPath, window string) error

// guiWindows are the arguments of :gui.
var guiWindows = []string{
	"front", // tabs of the front window
	"new",   // a window of its own
	"pick",  // ask
}

// guiWindow returns the argument of :gui that arg is or abbreviates.
func guiWindow(arg string) (string, bool) {
	if arg == "" {
		return "", true
	}
	for _, w := range guiWindows {
		if strings.HasPrefix(w, arg) {
			return w, true
		}
	}
	return "", false
}

// SetGUIHandoff installs the hook :gui uses (see GUIHandoffFunc). Hosts without
// a graphical editor -- every host but the macOS terminal frontend today --
// simply leave it unset.
func (e *Engine) SetGUIHandoff(fn GUIHandoffFunc) { e.guiHandoff = fn }

// exGui implements :gui [front | new | pick].
func (e *Engine) exGui(c *exCmd) error {
	window, ok := guiWindow(trimExBlanks(c.arg))
	if !ok {
		return fmt.Errorf("Usage: gui [front | new | pick]")
	}
	if e.guiHandoff == nil {
		return fmt.Errorf("No graphical editor is available from this session")
	}
	f, err := os.CreateTemp("", "govi-session-*.json")
	if err != nil {
		return fmt.Errorf("gui: %v", err)
	}
	path := f.Name()
	f.Close()
	if err := e.WriteSession(path); err != nil {
		os.Remove(path)
		return fmt.Errorf("gui: %v", err)
	}
	// Release the advisory locks before the handoff, not after. GoVi.app opens
	// the files as soon as it is asked, and a lock still held here makes it
	// open them read-only ("already locked, session is read-only"). Take the
	// locks back if the handoff fails: this session keeps editing, still
	// modified, and its recovery file stays.
	restoreLocks := e.releaseLocksForHandoff()
	if err := e.guiHandoff(path, window); err != nil {
		restoreLocks()
		os.Remove(path)
		return fmt.Errorf("gui: %v", err)
	}
	// The session belongs to the GUI now. Exit without the "No write since last
	// change" guard (the changes are not being discarded, they are moving) and
	// without leaving a recovery file behind for changes another editor now
	// holds.
	e.removeRecovery()
	e.quit = true
	return nil
}

// releaseLocksForHandoff drops every advisory edit lock and returns a function
// that takes those same locks back. :gui calls it around the handoff.
func (e *Engine) releaseLocksForHandoff() func() {
	type held struct {
		x    *exf
		path string
	}
	var hs []held
	e.eachExf(func(x *exf) {
		if x.lockF == nil {
			return
		}
		path := x.lockPath
		if path == "" && x.name != "" {
			path = e.canonicalPath(x.name)
		}
		if path != "" {
			hs = append(hs, held{x, path})
		}
	})
	e.releaseLocks()
	return func() {
		for _, h := range hs {
			if h.x.acquireLock(h.path) != lockUnavail {
				continue
			}
			// Someone else took the lock while it was released. This session
			// is staying, so it must not write over the holder.
			for _, s := range h.x.scrq {
				s.opts.b["readonly"] = true
				s.msg = fmt.Sprintf("%s: already locked, session is read-only", s.name)
				s.msgKind = MsgInfo
			}
		}
	}
}
