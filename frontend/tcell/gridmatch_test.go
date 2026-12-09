package tcell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tc "github.com/gdamore/tcell/v2"

	"govi/engine"
	"govi/frontend/grid"
)

// setupMatch is setup that also returns the frontend, so a test can compose
// the same view through the grid and through paintNow.
func setupMatch(t *testing.T, content string, w, h int) (*engine.Engine, *Frontend, tc.SimulationScreen) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	sim := tc.NewSimulationScreen("")
	fe, err := NewWithScreen(sim)
	if err != nil {
		t.Fatal(err)
	}
	sim.SetSize(w, h)
	eng := newTestEngine(t, fe)
	fe.Attach(eng)
	if err := eng.Open(path); err != nil {
		t.Fatal(err)
	}
	eng.Resize(textRows(h), w)
	return eng, fe, sim
}

// normRow turns a drawn row into comparable text. A continuation cell is a
// space in the grid (Rune 0) and U+00A0 in the terminal; both are blanks.
func normRow(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == 0 || r == '\u00a0' {
			r = ' '
		}
		b.WriteRune(r)
	}
	return strings.TrimRight(b.String(), " ")
}

func gridNormRows(g grid.Grid) []string {
	out := gridRowsOf(g)
	for i := range out {
		out[i] = normRow(out[i])
	}
	return out
}

// frameRows reads the cells paintNow composed, before tcell's wide-character
// diff. A continuation cell is a blank, as the grid stores it.
func frameRows(f *Frontend) []string {
	w, h := f.frameW, f.frameH
	out := make([]string, h)
	for y := 0; y < h; y++ {
		var b strings.Builder
		for x := 0; x < w; x++ {
			c := f.frame[y*w+x]
			r := c.r
			if c.cont || r == 0 {
				r = ' '
			}
			b.WriteRune(r)
		}
		out[y] = strings.TrimRight(b.String(), " ")
	}
	return out
}

// matchGrid fails when the grid composer and the terminal frontend disagree
// on the screen or the cursor for one view.
func matchGrid(t *testing.T, eng *engine.Engine, fe *Frontend, sim tc.SimulationScreen, w, h int) grid.Grid {
	t.Helper()
	var g grid.Grid
	eng.WithView(func(v engine.View) {
		g = grid.Compose(v, h, w)
		fe.paintNow(v)
	})
	tcRows := frameRows(fe)
	gRows := gridNormRows(g)
	for y := 0; y < h; y++ {
		if normRow(tcRows[y]) != gRows[y] {
			t.Errorf("row %d differs:\n tcell=%q\n grid =%q", y, normRow(tcRows[y]), gRows[y])
		}
	}
	tcx, tcy, vis := sim.GetCursor()
	if g.CursorVisible != vis || (vis && (g.CursorX != tcx || g.CursorY != tcy)) {
		t.Errorf("cursor differs: tcell=(%d,%d) vis=%v grid=(%d,%d) vis=%v",
			tcx, tcy, vis, g.CursorX, g.CursorY, g.CursorVisible)
	}
	if vis && (g.CursorX < 0 || g.CursorX >= w || g.CursorY < 0 || g.CursorY >= h) {
		t.Errorf("cursor (%d,%d) is outside the %dx%d window", g.CursorX, g.CursorY, w, h)
	}
	return g
}

// D437: a colon line longer than a 20-column window wraps, and the cursor
// stays on the grid, in both frontends.
func TestGridColonWrapMatchesTcell(t *testing.T) {
	eng, fe, sim := setupMatch(t, "x\n", 20, 6)
	typeRunes(eng, ":"+strings.Repeat("a", 30))
	matchGrid(t, eng, fe, sim, 20, 6)
}

// D437: the same wrap with wide characters. One that does not fit at the
// end of a row goes to the next row.
func TestGridWideColonWrapMatchesTcell(t *testing.T) {
	eng, fe, sim := setupMatch(t, "x\n", 20, 6)
	typeRunes(eng, ":s/"+strings.Repeat("\u65e5", 12))
	matchGrid(t, eng, fe, sim, 20, 6)
}

// D438: :set columns=40 on a 60-column window lays both frontends out at 40.
// Mouse positions asked at the window width map through that 40.
func TestGridSetColumnsMatchesTcell(t *testing.T) {
	line := strings.Repeat("0123456789", 5)
	var b strings.Builder
	for i := 0; i < 10; i++ {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	const w, h = 60, 8
	eng, fe, sim := setupMatch(t, b.String(), w, h)
	typeRunes(eng, ":set co=40\rG")
	matchGrid(t, eng, fe, sim, w, h)

	eng.WithView(func(v engine.View) {
		// Row 1 column 0 is the wrap of a 50-character line at 40 columns,
		// whether the caller passes the window width or the screen width.
		pWin := grid.Locate(v, h, w, 0, 1)
		pScr := grid.Locate(v, h, 40, 0, 1)
		if pWin != pScr {
			t.Errorf("Locate(window) = %+v, Locate(screen) = %+v", pWin, pScr)
		}
		x1, y1, ok1 := grid.CellOf(v, h, w, pWin)
		x2, y2, ok2 := grid.CellOf(v, h, 40, pWin)
		if !ok1 || !ok2 || x1 != x2 || y1 != y2 {
			t.Errorf("CellOf window (%d,%d) %v, screen (%d,%d) %v", x1, y1, ok1, x2, y2, ok2)
		}
	})
}

// D438: :set lines=6 on an 8-row window, then ^G. The file info is on the
// 6-line screen's status row; the rows below it stay blank.
func TestGridSetLinesFileInfoMatchesTcell(t *testing.T) {
	line := strings.Repeat("0123456789", 5)
	var b strings.Builder
	for i := 0; i < 10; i++ {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	const w, h = 60, 8
	eng, fe, sim := setupMatch(t, b.String(), w, h)
	typeRunes(eng, ":set li=6\r")
	eng.Input(engine.KeyEvent{Rune: 'g', Mods: engine.ModCtrl})
	matchGrid(t, eng, fe, sim, w, h)
}

// D438: ex output after :set lines is drawn inside the shorter screen, with
// the continue prompt on that screen's bottom row.
func TestGridSetLinesOutputMatchesTcell(t *testing.T) {
	line := strings.Repeat("0123456789", 5)
	var b strings.Builder
	for i := 0; i < 10; i++ {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	const w, h = 60, 8
	eng, fe, sim := setupMatch(t, b.String(), w, h)
	typeRunes(eng, ":set li=6\r:1,8p\r")
	matchGrid(t, eng, fe, sim, w, h)
}
