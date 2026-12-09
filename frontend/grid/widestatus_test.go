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
