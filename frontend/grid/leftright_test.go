package grid_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"govi/engine"
	"govi/frontend/grid"
)

// D143: on a leftright screen the mouse maps through the shift. A click
// lands on the character drawn there; a caret scrolled off the left is not
// on the screen. A selection highlights the shifted cells.
func TestLeftRightLocate(t *testing.T) {
	l1 := strings.Repeat("0123456789", 12)
	path := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(path, []byte(l1+"\nshort\n"+l1+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := engine.New(noopFrontend{}, engine.Options{})
	if err := e.Open(path); err != nil {
		t.Fatal(err)
	}
	e.Resize(23, 80)
	feed(e, ":set leftright\r$")
	var vp engine.Viewport
	e.WithView(func(v engine.View) { vp = v.Viewport() })
	if !vp.LeftRight || vp.LeftCol != 48 {
		t.Fatalf("viewport %+v, want leftright shifted 48", vp)
	}
	g := compose(e, 24, 80)
	if got := row(&g, 0); got != l1[48:] {
		t.Errorf("row 0 = %q", got)
	}
	if got := row(&g, 3); got != "" {
		t.Errorf("row 3 = %q, want no ~ on a shifted screen", got)
	}
	if !g.CursorVisible || g.CursorX != 71 || g.CursorY != 0 {
		t.Errorf("cursor (%d,%d) vis=%v, want (71,0)", g.CursorX, g.CursorY, g.CursorVisible)
	}
	e.WithView(func(v engine.View) {
		if p := grid.Locate(v, 24, 80, 0, 0); p != (engine.Pos{Line: 1, Col: 48}) {
			t.Errorf("Locate(0,0) = %+v, want line 1 col 48", p)
		}
		if p := grid.Locate(v, 24, 80, 10, 2); p != (engine.Pos{Line: 3, Col: 58}) {
			t.Errorf("Locate(10,2) = %+v, want line 3 col 58", p)
		}
		if p := grid.Locate(v, 24, 80, 3, 1); p != (engine.Pos{Line: 2, Col: 5}) {
			t.Errorf("Locate(3,1) = %+v, want the end of \"short\"", p)
		}
		if x, y, vis := grid.CellOf(v, 24, 80, engine.Pos{Line: 1, Col: 119}); !vis || x != 71 || y != 0 {
			t.Errorf("CellOf(1,119) = (%d,%d) %v, want (71,0)", x, y, vis)
		}
		if _, _, vis := grid.CellOf(v, 24, 80, engine.Pos{Line: 1, Col: 10}); vis {
			t.Errorf("CellOf(1,10) is visible; it is scrolled off the left")
		}
		sel := grid.ComposeSel(v, 24, 80, &grid.Selection{A: engine.Pos{Line: 1, Col: 50}, B: engine.Pos{Line: 1, Col: 52}})
		for x := 0; x < 6; x++ {
			rev := sel.At(x, 0).Style&engine.StyleReverse != 0
			if want := x == 2 || x == 3; rev != want {
				t.Errorf("cell %d selected %v, want %v", x, rev, want)
			}
		}
	})
}
