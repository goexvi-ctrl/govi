package engine

import (
	"path/filepath"
	"testing"
)

// mapPlaceFixture is D508's fixture on a 24x80 terminal: a.txt a1..a7,
// b.txt b1..b40, n.txt n1..n100 and tags "word<Tab>b.txt<Tab>20", with
// file open.
func mapPlaceFixture(t *testing.T, file string) *Engine {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	writeTemp(t, dir, "a.txt", "a1 word\n"+prefixedLines("a", 7)[3:])
	writeTemp(t, dir, "b.txt", prefixedLines("b", 40))
	writeTemp(t, dir, "n.txt", prefixedLines("n", 100))
	writeTemp(t, dir, "tags", "word\tb.txt\t20\n")
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.Open(file); err != nil {
		t.Fatal(err)
	}
	e.Resize(23, 80)
	return e
}

// TestMapPlacesEachCommand is D508: nvi's vi loop calls vs_refresh after
// every command, also while the keys of a map or an @ buffer wait; that
// does not draw, but it places the screen map (vs_paint sections 5-7). So a
// file switch in a map puts the line it set at the top (a new file) or the
// middle (a tag), and the motions after it move on that screen; a motion
// that leaves the screen scrolls from where the command before it left the
// screen. govi placed the screen once, from the cursor after the whole map.
// Each case was checked against the nvi oracle with goterm; typed keys
// already matched.
func TestMapPlacesEachCommand(t *testing.T) {
	cases := []struct {
		name, file, mapping, keys string
		top, line                 int64
		col                       int
	}{
		{"e jj", "a.txt", "map Q :e b.txt\x16\rjj", "Q", 1, 3, 0},
		{"e jjx", "a.txt", "map Q :e b.txt\x16\rjjx", "Q", 1, 3, 0},
		{"e 20G", "a.txt", "map Q :e b.txt\x16\r20G", "Q", 1, 20, 0},
		{"e 30Gx", "a.txt", "map Q :e b.txt\x16\r30Gx", "Q", 8, 30, 0},
		{"tag jj", "a.txt", "map Q :tag word\x16\rjj", "Q", 9, 22, 0},
		{"30Gkk", "n.txt", "map Q 30Gkk", "Q", 8, 28, 0},
		{"60Gkk", "n.txt", "map Q 60Gkk", "Q", 49, 58, 0},
		{"GH", "n.txt", "map Q GH", "Q", 78, 78, 0},
		{"insert", "n.txt", "map Q 30Gofoo\x16\x1bkk", "Q", 9, 29, 0},
	}
	for _, c := range cases {
		e := mapPlaceFixture(t, c.file)
		if err := e.exExecute(c.mapping); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		drive(e, c.keys)
		s := e.scr
		if s.top != c.top || s.cursor.Line != c.line {
			t.Errorf("%s: in %s top %d line %d; want top %d line %d", c.name,
				filepath.Base(s.name), s.top, s.cursor.Line, c.top, c.line)
		}
	}

	// An @ buffer: its keys are not mapped, but they wait all the same.
	// The buffer's lines end in a newline, which moves down a line.
	e := mapPlaceFixture(t, "a.txt")
	drive(e, "Go:e b.txt\x1bojj\x1b")
	typeColon(e, "w")
	drive(e, "8G\"a2yy@a")
	if s := e.scr; filepath.Base(s.name) != "b.txt" || s.top != 1 || s.cursor.Line != 4 {
		t.Errorf("@a: in %s top %d line %d; want b.txt top 1 line 4", filepath.Base(s.name), s.top, s.cursor.Line)
	}
	e = mapPlaceFixture(t, "n.txt")
	drive(e, "Go30Gkk\x1b\"ayy1G@a")
	if s := e.scr; s.top != 8 || s.cursor.Line != 29 {
		t.Errorf("@a 30Gkk: top %d line %d; want top 8 line 29", s.top, s.cursor.Line)
	}

	// Typed keys place the screen per key, as before.
	e = mapPlaceFixture(t, "n.txt")
	drive(e, "30Gkk")
	if s := e.scr; s.top != 8 || s.cursor.Line != 28 {
		t.Errorf("typed 30Gkk: top %d line %d; want top 8 line 28", s.top, s.cursor.Line)
	}
}

// TestMapPlacesLeftRight: the leftright shift is part of that placement, so
// "$200h" in a map shifts to the end of the line and back by sidescroll
// steps, as typed keys do (nvi: cursor column 3 of the screen).
func TestMapPlacesLeftRight(t *testing.T) {
	long := ""
	for i := 0; i < 30; i++ {
		long += "0123456789"
	}
	for _, keys := range []string{"Q", "$200h"} {
		e, _, _ := newTestEngine(t, long+"\n")
		e.Resize(23, 80)
		typeColon(e, "set leftright")
		typeColon(e, "map Q $200h")
		drive(e, keys)
		if s := e.scr; s.cursor.Col != 99 || s.leftCol != 96 || s.lrCursorX() != 3 {
			t.Errorf("%s: col %d left %d x %d; want 99, 96, 3", keys, s.cursor.Col, s.leftCol, s.lrCursorX())
		}
	}
}
