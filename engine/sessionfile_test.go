package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// guiHandOver is a :gui handoff of e's only buffer: e lets go of its lock and
// its recovery file, and the engine returned opens path and takes the session.
func guiHandOver(t *testing.T, e *Engine, path string) *Engine {
	t.Helper()
	var got *Engine
	e.SetGUIHandoff(func(p, _ string) error {
		s, err := ReadSession(p)
		if err != nil {
			return err
		}
		os.Remove(p)
		got = optionEngine(t, path)
		return got.ApplySession(s, 0)
	})
	if err := e.exExecute("gui"); err != nil {
		t.Fatal(err)
	}
	return got
}

// A file another program changed before :gui is not written over by a :w after
// it.
func TestGuiKeepsDiskCheck(t *testing.T) {
	path := writeTemp(t, t.TempDir(), "f.txt", "one\ntwo\n")
	e := optionEngine(t, path)
	drive(e, "x")
	rewriteInPlace(t, path, "theirs\n")
	got := guiHandOver(t, e, path)
	if err := got.exExecute("w"); err == nil || !strings.Contains(err.Error(), "modified more recently") {
		t.Errorf(":w = %v", err)
	}
	fileIs(t, path, "theirs\n")
	if err := got.exExecute("w!"); err != nil {
		t.Fatal(err)
	}
	fileIs(t, path, "ne\ntwo\n")

	// With no such change :w just writes.
	e = got
	drive(e, "x")
	got = guiHandOver(t, e, path)
	if err := got.exExecute("w"); err != nil {
		t.Fatal(err)
	}
	fileIs(t, path, "e\ntwo\n")
}

// Nor does :w write over the file whose name :f gave the buffer.
func TestGuiKeepsNameChanged(t *testing.T) {
	for _, edit := range []string{"", "x"} {
		dir := t.TempDir()
		path := writeTemp(t, dir, "f.txt", "one\n")
		other := writeTemp(t, dir, "other.txt", "other\n")
		e := optionEngine(t, path)
		drive(e, edit)
		if err := e.exExecute("f " + other); err != nil {
			t.Fatal(err)
		}
		want := bufText(e)
		got := guiHandOver(t, e, other)
		if bufText(got) != want || got.scr.modified != (edit != "") {
			t.Errorf("edit %q: text %q, modified %v", edit, bufText(got), got.scr.modified)
		}
		if err := got.exExecute("w"); err == nil || !strings.Contains(err.Error(), "exists, not written") {
			t.Errorf("edit %q: :w = %v", edit, err)
		}
		fileIs(t, other, "other\n")
	}
}

// The receiving session has the file locked, whether it took the text from the
// session or not.
func TestGuiKeepsLock(t *testing.T) {
	if !advisoryLocksWork(t) {
		t.Skip("advisory locks are not available")
	}
	for _, edit := range []string{"", "x"} {
		path := writeTemp(t, t.TempDir(), "f.txt", "one\n")
		e := optionEngine(t, path)
		drive(e, edit)
		got := guiHandOver(t, e, path)
		if got.scr.opts.Bool("readonly") {
			t.Errorf("edit %q: the session became read-only: %s", edit, got.scr.msg)
		}
		if peer := optionEngine(t, path); !peer.scr.lockedOut {
			t.Errorf("edit %q: another editor can take the file", edit)
		}
		if err := got.exExecute("w"); err != nil {
			t.Errorf("edit %q: :w: %v", edit, err)
		}
		if peer := optionEngine(t, path); !peer.scr.lockedOut {
			t.Errorf("edit %q: the lock is gone after :w", edit)
		}
	}
}

// Another editor that took the file during the handoff keeps it.
func TestGuiLockTakenByAnother(t *testing.T) {
	if !advisoryLocksWork(t) {
		t.Skip("advisory locks are not available")
	}
	path := writeTemp(t, t.TempDir(), "f.txt", "one\n")
	e := optionEngine(t, path)
	drive(e, "x")
	s := e.Session()
	e.releaseLocks()
	holder := optionEngine(t, path)
	got := optionEngine(t, path)
	if err := got.ApplySession(s, 0); err != nil {
		t.Fatal(err)
	}
	if !got.scr.opts.Bool("readonly") || !got.scr.lockedOut || got.scr.lockF != nil {
		t.Error("the session does not see the other editor's lock")
	}
	if bufText(got) != "ne" || holder.scr.lockF == nil {
		t.Errorf("text %q, holder's lock %v", bufText(got), holder.scr.lockF != nil)
	}
}

// An unmodified buffer keeps its text when its file no longer has it, with the
// undo history that belongs to it.
func TestGuiKeepsTextOfChangedFile(t *testing.T) {
	for _, gone := range []bool{false, true} {
		path := writeTemp(t, t.TempDir(), "f.txt", "one\ntwo\n")
		e := optionEngine(t, path)
		drive(e, "x")
		if err := e.exExecute("w"); err != nil {
			t.Fatal(err)
		}
		if gone {
			os.Remove(path)
		} else {
			rewriteInPlace(t, path, "a\nb\nc\n")
		}
		got := guiHandOver(t, e, path)
		if bufText(got) != "ne\ntwo" || got.scr.modified {
			t.Errorf("gone %v: text %q, modified %v", gone, bufText(got), got.scr.modified)
		}
		drive(got, "u")
		if bufText(got) != "one\ntwo" {
			t.Errorf("gone %v: after u: %q", gone, bufText(got))
		}
		err := got.exExecute("w")
		if gone != (err == nil) {
			t.Errorf("gone %v: :w = %v", gone, err)
		}
	}
	// The usual one is still read from its file.
	path := writeTemp(t, t.TempDir(), "f.txt", "one\n")
	if b := optionEngine(t, path).Session().Buffers[0]; b.HasText || b.Lines != nil || b.Disk != nil {
		t.Errorf("an unchanged file's text was sent: %+v", b)
	}
	if b := optionEngine(t, filepath.Join(t.TempDir(), "new")).Session().Buffers[0]; b.HasText {
		t.Error("a new file's empty text was sent")
	}
}

// The text of a buffer whose write failed exists nowhere else.
func TestGuiKeepsTextOfFailedWrite(t *testing.T) {
	path := writeTemp(t, t.TempDir(), "f.txt", "one\n")
	e := optionEngine(t, path)
	e.scr.writeFailed = path
	rewriteInPlace(t, path, "o")
	got := guiHandOver(t, e, path)
	if bufText(got) != "one" || !got.scr.modified {
		t.Errorf("text %q, modified %v", bufText(got), got.scr.modified)
	}
}

// The unwritten text has a recovery file from the start: the terminal session
// has removed its own.
func TestGuiWritesRecoveryFile(t *testing.T) {
	path := writeTemp(t, t.TempDir(), "f.txt", "one\n")
	e := optionEngine(t, path)
	drive(e, "x")
	got := guiHandOver(t, e, path)
	if got.scr.recoverPath == "" {
		t.Fatal("no recovery file")
	}
	if text := recText(t, got.scr.recoverPath); text != "ne" {
		t.Errorf("recovery text = %q", text)
	}
}
