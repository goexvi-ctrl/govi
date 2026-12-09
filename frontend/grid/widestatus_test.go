package grid_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"govi/engine"
	"govi/frontend/grid"
)

// gridWant checks that row y of g shows each rune of want from column x0, a
// wide one followed by a blank continuation cell (Rune 0), as in the text
// rows.
func gridWant(t *testing.T, g *grid.Grid, y, x0 int, want string) {
	t.Helper()
	x := x0
	for _, r := range want {
		if got := g.At(x, y).Rune; got != r {
			t.Fatalf("row %d col %d = %q, want %q (row %q)", y, x, got, r, row(g, y))
		}
		if engine.GlyphWidth(r) == 2 {
			if got := g.At(x+1, y).Rune; got != 0 {
				t.Fatalf("row %d col %d = %q, want a continuation cell", y, x+1, got)
			}
			x++
		}
		x++
	}
}

func openGridEngine(t *testing.T, content string, rows, cols int) *engine.Engine {
	t.Helper()
	path := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	e := engine.New(noopFrontend{}, engine.Options{})
	if err := e.Open(path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Close() })
	e.Resize(rows-1, cols)
	return e
}

// D439: GoVi.app draws wide characters on the colon line two columns each,
// with the cursor after them.
func TestGridWideColonLine(t *testing.T) {
	e := openGridEngine(t, "x\n", 6, 40)
	feed(e, ":e 日本語.txt")
	g := compose(e, 6, 40)
	gridWant(t, &g, 5, 0, ":e 日本語.txt")
	if g.CursorX != 13 || g.CursorY != 5 {
		t.Fatalf("cursor (%d,%d), want (13,5)", g.CursorX, g.CursorY)
	}
}

// D439: a status message and ex output with wide characters are drawn whole.
func TestGridWideMessage(t *testing.T) {
	e := openGridEngine(t, "x\n", 6, 80)
	feed(e, ":f 日本.txt\r")
	g := compose(e, 6, 80)
	gridWant(t, &g, 5, 0, "日本.txt: name changed")

	// Output over the screen (the message area): a narrow screen splits it.
	e = openGridEngine(t, "x\n", 6, 40)
	feed(e, ":f 日本.txt\r")
	g = compose(e, 6, 40)
	found := false
	for y := 0; y < g.Rows; y++ {
		if strings.HasPrefix(row(&g, y), "日") {
			gridWant(t, &g, y, 0, "日本.txt: name changed")
			found = true
		}
	}
	if !found {
		t.Fatalf("no row with the name: %q", []string{row(&g, 0), row(&g, 1), row(&g, 2), row(&g, 3), row(&g, 4), row(&g, 5)})
	}
}

// D464: a combining mark draws on the preceding cell, in a buffer row and
// on the colon line, and the cursor does not sit on a blank column.
func TestGridCombiningMark(t *testing.T) {
	e := openGridEngine(t, "e\u0301x\n", 4, 20)
	g := compose(e, 4, 20)
	if gl := g.At(0, 0); gl.Rune != 'e' || len(gl.Comb) != 1 || gl.Comb[0] != '\u0301' {
		t.Fatalf("cell 0 = %+v, want e + U+0301", gl)
	}
	if gl := g.At(1, 0); gl.Rune != 'x' {
		t.Fatalf("cell 1 = %q, want x (the mark took a column)", gl.Rune)
	}
	feed(e, "l")
	g = compose(e, 4, 20)
	if g.CursorX != 1 {
		t.Fatalf("l cursor x %d, want 1", g.CursorX)
	}
	// Typing a mark on the colon line composes it (NFC). A completed NFD
	// name is stored as-is, and the colon line draws the mark on the e.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "cafe\u0301z"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	e.SetCwd(dir)
	feed(e, ":e caf")
	e.Input(engine.KeyEvent{Key: engine.KeyTab})
	g = compose(e, 4, 20)
	gl, x, ok := combAt(&g, 3, 'e', '\u0301')
	if !ok {
		t.Fatalf("colon row %q has no e+U+0301 (cell %v)", row(&g, 3), gl)
	}
	if got := g.At(x+1, 3).Rune; got != 'z' {
		t.Fatalf("column after the accented e = %q, want z", got)
	}
}

// combAt returns the column of the cell on row y whose rune is base and
// whose combining marks are exactly mark.
func combAt(g *grid.Grid, y int, base, mark rune) (grid.Glyph, int, bool) {
	for x := 0; x < g.Cols; x++ {
		gl := g.At(x, y)
		if gl.Rune == base && len(gl.Comb) == 1 && gl.Comb[0] == mark {
			return gl, x, true
		}
	}
	return grid.Glyph{}, 0, false
}

// D451: a C1 control character is \xNN in the text and on the colon line.
func TestGridC1Control(t *testing.T) {
	e := openGridEngine(t, "a\u0080b\n", 4, 20)
	g := compose(e, 4, 20)
	gridWant(t, &g, 0, 0, `a\x80b`)
	feed(e, "$")
	g = compose(e, 4, 20)
	if g.CursorX != 5 {
		t.Fatalf("$: cursor x %d, want 5", g.CursorX)
	}
	feed(e, ":s/\u0085")
	g = compose(e, 4, 20)
	gridWant(t, &g, 3, 0, `:s/\x85`)
	if g.CursorX != 7 {
		t.Fatalf("colon cursor x %d, want 7", g.CursorX)
	}
}
