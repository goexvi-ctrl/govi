package engine

import (
	"os"
	"path/filepath"
	"testing"
)

// D122: quitting the last displayed screen brings back a background screen
// (nvi vi/vi.c vi(): vs_discard, then vs_swap), instead of exiting.

// bgFixture returns an engine on main.txt with b.txt and c.txt beside it.
func bgFixture(t *testing.T) (e *Engine, main, b, c string) {
	t.Helper()
	e, _, main = newTestEngine(t, "one\ntwo\nthree\n")
	dir := filepath.Dir(main)
	b = filepath.Join(dir, "b.txt")
	c = filepath.Join(dir, "c.txt")
	if err := os.WriteFile(b, []byte("bee1\nbee2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c, []byte("see1\nsee2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return e, main, b, c
}

// :Edit b.txt, :bg, :q -> b.txt comes back full-size; the editor runs on.
func TestQuitLastScreenRestoresBackground(t *testing.T) {
	e, _, b, _ := bgFixture(t)
	rows, cols := e.scr.rows, e.scr.cols
	typeColon(e, "Edit "+b)
	typeColon(e, "bg")
	typeColon(e, "q")
	if e.ShouldQuit() {
		t.Fatal(":q exited with a screen in the background")
	}
	if len(e.screens) != 1 || len(e.bg) != 0 || e.scr.name != b {
		t.Fatalf("want b.txt displayed alone, got name=%q screens=%d bg=%d", e.scr.name, len(e.screens), len(e.bg))
	}
	if e.scr.rows != rows || e.scr.cols != cols || e.scr.roff != 0 || e.scr.coff != 0 {
		t.Fatalf("restored screen geometry %dx%d at %d,%d, want %dx%d at 0,0",
			e.scr.rows, e.scr.cols, e.scr.roff, e.scr.coff, rows, cols)
	}
	if screenText(e.scr) != "bee1\nbee2" {
		t.Fatalf("restored text = %q", screenText(e.scr))
	}
	typeColon(e, "q")
	if !e.ShouldQuit() {
		t.Fatal(":q of the last screen with nothing in the background must exit")
	}
}

// A modified file held only by a background screen is not lost: :q! of the
// displayed screen brings it back, still modified, and :q then refuses.
func TestQuitBangKeepsModifiedBackground(t *testing.T) {
	e, main, b, _ := bgFixture(t)
	typeColon(e, "Edit "+b)
	drive(e, "x")
	typeColon(e, "bg")
	drive(e, "x")
	typeColon(e, "q!")
	if e.ShouldQuit() || e.scr.name != b {
		t.Fatalf(":q! should bring back b.txt, quit=%v name=%q", e.ShouldQuit(), e.scr.name)
	}
	if !e.scr.dirty() || screenText(e.scr) != "ee1\nbee2" {
		t.Fatalf("b.txt changes lost: dirty=%v text=%q", e.scr.dirty(), screenText(e.scr))
	}
	typeColon(e, "q")
	if e.ShouldQuit() {
		t.Fatal(":q of the modified b.txt must refuse")
	}
	if readFile(t, main) != "one\ntwo\nthree\n" {
		t.Fatal(":q! must not write main.txt")
	}
}

// :wq, :x and ZZ write the displayed file, then bring back the background
// screen.
func TestWriteQuitRestoresBackground(t *testing.T) {
	for _, quit := range []string{":wq\r", ":x\r", "ZZ"} {
		e, main, b, _ := bgFixture(t)
		typeColon(e, "Edit "+b)
		typeColon(e, "bg")
		drive(e, "x"+quit)
		if e.ShouldQuit() || e.scr.name != b {
			t.Fatalf("%q: want b.txt back, quit=%v name=%q", quit, e.ShouldQuit(), e.scr.name)
		}
		if got := readFile(t, main); got != "ne\ntwo\nthree\n" {
			t.Fatalf("%q: main.txt = %q, want the write", quit, got)
		}
	}
}

// With several background screens the one backgrounded first comes back
// first (vs_getbg(sp, NULL) takes the head of gp->hq; :bg appends).
func TestQuitRestoresOldestBackground(t *testing.T) {
	e, _, b, c := bgFixture(t)
	typeColon(e, "Edit "+b)
	typeColon(e, "bg")
	typeColon(e, "Edit "+c)
	typeColon(e, "bg")
	for _, want := range []string{b, c} {
		typeColon(e, "q")
		if e.ShouldQuit() || e.scr.name != want {
			t.Fatalf("want %s back, quit=%v name=%q", filepath.Base(want), e.ShouldQuit(), e.scr.name)
		}
	}
	typeColon(e, "q")
	if !e.ShouldQuit() {
		t.Fatal("the last :q must exit")
	}
}

// :E file sets the alternate name of the screen it ran in (nvi ex_edit calls
// set_alt_name before splitting), and screen_init copies that name into the
// new screen (D477). After :bg, ^^ on the old screen edits b.txt -- sharing
// the background screen's file. ^^ in the new screen re-edits b.txt too,
// because the copied name is b.txt (D040, left for discussion; no separate
// ^^ change).
func TestEditNewScreenSetsAltName(t *testing.T) {
	for _, cmd := range []string{"Edit ", "vs "} {
		e, _, b, _ := bgFixture(t)
		e.Resize(23, 80)
		typeColon(e, cmd+b)
		if e.scr.altFile != b {
			t.Fatalf("%q: new screen alt = %q, want %q", cmd, e.scr.altFile, b)
		}
		typeColon(e, "bg")
		e.Input(KeyEvent{Rune: '^', Mods: ModCtrl})
		if e.scr.name != b {
			t.Fatalf("%q: ^^ after :bg: name=%q msg=%q, want b.txt", cmd, e.scr.name, e.scr.msg)
		}
		if e.scr.exf != e.bg[0].exf {
			t.Fatalf("%q: ^^ must share the background screen's b.txt", cmd)
		}
	}
}
