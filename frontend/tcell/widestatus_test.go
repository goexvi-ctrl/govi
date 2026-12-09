package tcell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tc "github.com/gdamore/tcell/v2"

	"govi/engine"
)

// cellRune returns the rune drawn at (x, y) on the simulation screen, 0 for
// an empty cell.
func cellRune(sim tc.SimulationScreen, x, y int) rune {
	cells, w, _ := sim.GetContents()
	rs := cells[y*w+x].Runes
	if len(rs) == 0 {
		return 0
	}
	return rs[0]
}

// wantRow checks that row y shows each rune of want at its column, a wide
// one taking two.
func wantRow(t *testing.T, sim tc.SimulationScreen, y, x0 int, want string) {
	t.Helper()
	x := x0
	for _, r := range want {
		if got := cellRune(sim, x, y); got != r {
			t.Fatalf("row %d col %d = %q, want %q (row %q)", y, x, got, r, rowsOf(t, sim)[y])
		}
		x += engine.GlyphWidth(r)
	}
}

func typeRunes(eng *engine.Engine, s string) {
	for _, r := range s {
		if r == '\r' {
			eng.Input(engine.KeyEvent{Key: engine.KeyEnter})
			continue
		}
		eng.Input(engine.KeyEvent{Rune: r})
	}
}

// D464: a combining mark is drawn on the preceding cell. The next column
// is the next character, not a blank.
func TestFrontendCombiningMark(t *testing.T) {
	eng, sim := setup(t, "e\u0301x\n", 20, 4)
	cells, _, _ := sim.GetContents()
	rs := cells[0].Runes
	if len(rs) < 2 || rs[0] != 'e' || rs[1] != '\u0301' {
		t.Fatalf("cell 0 runes = %q, want e + U+0301", string(rs))
	}
	if got := cellRune(sim, 1, 0); got != 'x' {
		t.Fatalf("col 1 = %q, want x", got)
	}
	typeRunes(eng, "l")
	if x, _, _ := sim.GetCursor(); x != 1 {
		t.Fatalf("l cursor x %d, want 1", x)
	}
	// A completed NFD name stays decomposed. The colon line draws the
	// mark on the e, and the next column is the next character.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "cafe\u0301z"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	eng.SetCwd(dir)
	typeRunes(eng, ":e caf")
	eng.Input(engine.KeyEvent{Key: engine.KeyTab})
	cells, w, h := sim.GetContents()
	found := false
	for x := 0; x < w; x++ {
		rs = cells[(h-1)*w+x].Runes
		if len(rs) >= 2 && rs[0] == 'e' && rs[1] == '\u0301' {
			if got := cellRune(sim, x+1, h-1); got != 'z' {
				t.Fatalf("column after the accented e = %q, want z", got)
			}
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("colon row %q has no e+U+0301", rowsOf(t, sim)[h-1])
	}
}

// D439: wide characters on the colon line take two columns each, and the
// cursor goes after them.
func TestFrontendWideColonLine(t *testing.T) {
	eng, sim := setup(t, "x\n", 40, 6)
	typeRunes(eng, ":e 日本語.txt")
	wantRow(t, sim, 5, 0, ":e 日本語.txt")
	if x, y, _ := sim.GetCursor(); x != 13 || y != 5 {
		t.Fatalf("cursor (%d,%d), want (13,5)", x, y)
	}
}

// D439: a status message with wide characters is drawn whole.
func TestFrontendWideStatusMessage(t *testing.T) {
	eng, sim := setup(t, "x\n", 80, 6)
	typeRunes(eng, ":f 日本.txt\r")
	wantRow(t, sim, 5, 0, "日本.txt: name changed")
	if row := rowsOf(t, sim)[5]; !strings.Contains(row, "line 1 of 1") {
		t.Fatalf("status row %q", row)
	}
}

// D439: a colon line of wide characters wraps where they no longer fit; one
// that would cross the last column goes to the next row, and the cursor ends
// after the last one.
func TestFrontendWideColonWrap(t *testing.T) {
	eng, sim := setup(t, "x\n", 20, 6)
	typeRunes(eng, ":s/"+strings.Repeat("日", 12))
	// ":s/" and 8 wide characters take 19 columns; the 9th goes below.
	wantRow(t, sim, 4, 0, ":s/"+strings.Repeat("日", 8))
	if r := cellRune(sim, 19, 4); r != ' ' && r != 0 {
		t.Fatalf("last column of the first row = %q, want blank", r)
	}
	wantRow(t, sim, 5, 0, strings.Repeat("日", 4))
	if x, y, _ := sim.GetCursor(); x != 8 || y != 5 {
		t.Fatalf("cursor (%d,%d), want (8,5)", x, y)
	}

	// Filling the row exactly puts the cursor at the start of the next.
	eng2, sim2 := setup(t, "x\n", 20, 6)
	typeRunes(eng2, ":ss/"+strings.Repeat("日", 8))
	wantRow(t, sim2, 4, 0, ":ss/"+strings.Repeat("日", 8))
	if x, y, _ := sim2.GetCursor(); x != 0 || y != 5 {
		t.Fatalf("cursor (%d,%d), want (0,5)", x, y)
	}
}

// D451: a C1 control character on the colon line is \xNN.
func TestFrontendC1ColonLine(t *testing.T) {
	eng, sim := setup(t, "a\u0080b\n", 20, 4)
	wantRow(t, sim, 0, 0, `a\x80b`)
	typeRunes(eng, ":s/\u0085")
	wantRow(t, sim, 3, 0, `:s/\x85`)
	if x, _, _ := sim.GetCursor(); x != 7 {
		t.Fatalf("cursor x %d, want 7", x)
	}
}

// ColonLayout places characters as wrapColonLine draws them.
func TestColonLayout(t *testing.T) {
	cases := []struct {
		s      string
		w      int
		ex, ey int
	}{
		{"abc", 5, 3, 0},
		{"abcde", 5, 0, 1},
		{"abcdef", 5, 1, 1},
		{"ab日日", 5, 2, 1}, // the second wide one does not fit
		{"a日日", 5, 0, 1},  // fills the row exactly
		{"日", 1, 0, 1},    // too wide for any row: drawn anyway
	}
	for _, c := range cases {
		if x, y := engine.ColonLayout(c.s, c.w, nil); x != c.ex || y != c.ey {
			t.Errorf("ColonLayout(%q, %d) = (%d,%d), want (%d,%d)", c.s, c.w, x, y, c.ex, c.ey)
		}
	}
}
