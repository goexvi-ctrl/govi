package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Two screens on the same file share one buffer (nvi EXF): D121.

func ctrlW(e *Engine) { e.Input(KeyEvent{Rune: 'w', Mods: ModCtrl}) }

func screenText(s *screen) string {
	n := s.store.Lines()
	rows := make([]string, 0, n)
	for i := int64(1); i <= n; i++ {
		ln, _ := s.store.Get(i)
		rows = append(rows, string(ln))
	}
	return strings.Join(rows, "\n")
}

// :Edit with no name shares the file: an edit in the new screen shows in the
// old one, and :w from the old (formerly stale) screen writes the edited text
// rather than the text it was opened with.
func TestSharedEditNoNameWriteFromOtherScreen(t *testing.T) {
	e, _, path := newTestEngine(t, "one\ntwo\nthree\n")
	parent := e.scr
	typeColon(e, "Edit")
	if len(e.screens) != 2 || e.scr == parent {
		t.Fatalf("expected a new active screen, screens=%d", len(e.screens))
	}
	if e.scr.exf != parent.exf {
		t.Fatal(":Edit with no name must share the file with the parent screen")
	}
	drive(e, "dd")
	if got := screenText(parent); got != "two\nthree" {
		t.Fatalf("parent screen text = %q, want the shared edit", got)
	}
	if !parent.dirty() {
		t.Fatal("parent screen must report the shared file as modified")
	}
	ctrlW(e)
	if e.scr != parent {
		t.Fatal("^W should return to the parent screen")
	}
	typeColon(e, "w")
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "two\nthree\n" {
		t.Fatalf("file after :w from the other screen = %q, want %q", got, "two\nthree\n")
	}
	for _, s := range e.screens {
		if s.dirty() {
			t.Fatal("a write clears the modified state of the shared file in every screen")
		}
	}
}

// :Edit of a modified buffer shows the modified text and starts on the
// parent's cursor line (nvi ex_N_edit copies lno/cno).
func TestSharedEditShowsModifiedText(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\nthree\n")
	drive(e, "jx")
	typeColon(e, "Edit")
	if got := screenText(e.scr); got != "one\nwo\nthree" {
		t.Fatalf("new screen text = %q", got)
	}
	if !e.scr.dirty() {
		t.Fatal("new screen must show the shared file as modified")
	}
	if e.scr.cursor.Line != 2 {
		t.Fatalf("new screen cursor line = %d, want 2 (copied from the parent)", e.scr.cursor.Line)
	}
}

// :E and :vs naming the file already being edited attach to it too (nvi
// file_init matches device and inode).
func TestSharedEditByNameAndVsplit(t *testing.T) {
	for _, cmd := range []string{"E %s", "vs %s", "vs"} {
		e, _, path := newTestEngine(t, "one\ntwo\n")
		e.Resize(23, 80) // wide enough for a vertical split
		parent := e.scr
		arg := cmd
		if strings.Contains(cmd, "%s") {
			arg = fmt.Sprintf(cmd, path)
		}
		typeColon(e, arg)
		if len(e.screens) != 2 || e.scr.exf != parent.exf {
			t.Fatalf("%q: new screen must share the parent's file", arg)
		}
		drive(e, "x")
		if got := screenText(parent); got != "ne\ntwo" {
			t.Fatalf("%q: parent text = %q", arg, got)
		}
	}
}

// :q of one of two screens on a modified file closes it without the
// modified-file error; the file stays modified (and open) in the other
// screen, whose own :q then refuses (nvi file_m2 checks ep->refcnt).
func TestSharedQuitKeepsFile(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\nthree\n")
	parent := e.scr
	typeColon(e, "Edit")
	drive(e, "dd")
	typeColon(e, "q")
	if len(e.screens) != 1 || e.scr != parent {
		t.Fatalf(":q of a shared screen should close it, screens=%d", len(e.screens))
	}
	if e.ShouldQuit() {
		t.Fatal(":q of one shared screen must not exit the editor")
	}
	if !parent.dirty() || screenText(parent) != "two\nthree" {
		t.Fatalf("remaining screen lost the edit: dirty=%v text=%q", parent.dirty(), screenText(parent))
	}
	if parent.file == nil {
		t.Fatal("the backing file must stay open while a screen still shows it")
	}
	if !strings.Contains(parent.msg, "modified") {
		t.Fatalf("joined screen status = %q, want the fresh status line", parent.msg)
	}
	typeColon(e, "q")
	if e.ShouldQuit() {
		t.Fatal(":q of the last screen on a modified file must refuse")
	}
}

// Leaving a shared modified file with :e needs no !, and :e of a file
// already open in another screen attaches to it instead of re-reading it.
func TestSharedEditOtherAndAttach(t *testing.T) {
	e, _, path := newTestEngine(t, "one\ntwo\n")
	other := filepath.Join(filepath.Dir(path), "other.txt")
	if err := os.WriteFile(other, []byte("alpha\nbeta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	main := e.scr
	typeColon(e, "E "+other)
	drive(e, "dd") // other.txt modified in the new screen
	ctrlW(e)
	if e.scr != main {
		t.Fatal("^W should return to the first screen")
	}
	typeColon(e, "e "+other)
	if e.scr.exf != e.screens[1].exf {
		t.Fatal(":e of a file open in another screen must share it")
	}
	if got := screenText(e.scr); got != "beta" {
		t.Fatalf(":e attached text = %q, want the other screen's edit", got)
	}

	// Now both screens show other.txt (modified): :e back to the first file
	// needs no ! because the changes stay reachable in the other screen.
	typeColon(e, "e "+path)
	if e.scr.name != path {
		t.Fatalf(":e on a shared modified file should switch, name=%q msg=%q", e.scr.name, e.scr.msg)
	}
	if !e.screens[1].dirty() || screenText(e.screens[1]) != "beta" {
		t.Fatal("the other screen must keep the modified file")
	}
}

// A line inserted or deleted above another screen's map shifts that screen's
// top line and cursor with the text; inside the map only a cursor below the
// change moves (nvi vs_change). Undo moves them back.
func TestSharedLineShiftOtherScreen(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 40; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	e, _, _ := newTestEngine(t, b.String())
	e.Resize(23, 80)
	drive(e, "30Gz\r")
	parent := e.scr
	if parent.top != 30 || parent.cursor.Line != 30 {
		t.Fatalf("setup: top=%d cursor=%d", parent.top, parent.cursor.Line)
	}
	typeColon(e, "Edit")
	drive(e, "1G10dd")
	if parent.top != 20 || parent.cursor.Line != 20 {
		t.Fatalf("after deleting 10 lines above: top=%d cursor=%d, want 20/20", parent.top, parent.cursor.Line)
	}
	if got := string(parent.lineRunes(parent.cursor.Line)); got != "line 30" {
		t.Fatalf("other screen cursor is on %q, want it to stay on line 30's text", got)
	}
	drive(e, "u")
	if parent.top != 30 || parent.cursor.Line != 30 {
		t.Fatalf("after undo: top=%d cursor=%d, want 30/30", parent.top, parent.cursor.Line)
	}
	drive(e, "1G3Ox\x1b")
	if parent.top != 33 || parent.cursor.Line != 33 {
		t.Fatalf("after inserting 3 lines above: top=%d cursor=%d, want 33/33", parent.top, parent.cursor.Line)
	}
	// Inside the other screen's map, below its cursor: nothing moves.
	drive(e, "40Gdd")
	if parent.top != 33 || parent.cursor.Line != 33 {
		t.Fatalf("after a delete below the cursor: top=%d cursor=%d", parent.top, parent.cursor.Line)
	}
	// Inside the map, above the cursor: the cursor follows its line.
	drive(e, "34Gdd")
	if parent.top != 33 || parent.cursor.Line != 33 {
		t.Fatalf("after deleting the line below the other cursor: top=%d cursor=%d", parent.top, parent.cursor.Line)
	}
}

// A screen on another file is not affected, and a new screen over an unnamed
// buffer still gets a buffer of its own (nvi: a temporary file).
func TestSharedOnlySameFile(t *testing.T) {
	e, _, _ := twoFileSplit(t)
	a, b := e.screens[0], e.screens[1]
	if a.exf == b.exf {
		t.Fatal("screens on different files must not share")
	}
	e2 := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e2)
	e2.Resize(23, 80)
	drive(e2, "ihello\x1b")
	typeColon(e2, "Edit")
	if len(e2.screens) != 2 || e2.scr.exf == e2.screens[0].exf && e2.scr.exf == e2.screens[1].exf {
		t.Fatal("an unnamed buffer must not be shared by :Edit")
	}
}

// :q of the last displayed screen when the only other screen on the modified
// file is in the background: nvi file_m2 counts the background screen
// (ep->refcnt), so :q closes this screen and the background one comes back
// with the changes (D122).
func TestSharedQuitWithOnlyBackgroundShare(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\nthree\n")
	drive(e, "x")
	typeColon(e, "Edit")
	typeColon(e, "bg")
	if len(e.screens) != 1 || len(e.bg) != 1 {
		t.Fatalf("setup: screens=%d bg=%d", len(e.screens), len(e.bg))
	}
	hidden := e.bg[0]
	typeColon(e, "q")
	if e.ShouldQuit() {
		t.Fatal(":q must not exit: a background screen remains")
	}
	if e.scr != hidden || len(e.bg) != 0 {
		t.Fatalf(":q should bring the background screen back, bg=%d", len(e.bg))
	}
	if !e.scr.dirty() || screenText(e.scr) != "ne\ntwo\nthree" {
		t.Fatalf("restored screen lost the edit: dirty=%v text=%q", e.scr.dirty(), screenText(e.scr))
	}
	if e.scr.file == nil {
		t.Fatal("the backing file must stay open while a screen still shows it")
	}
	typeColon(e, "q")
	if e.ShouldQuit() {
		t.Fatal(":q of the last screen on a modified file must refuse")
	}
}
