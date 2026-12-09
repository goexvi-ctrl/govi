package grid_test

import (
	"math"
	"testing"

	"govi/engine"
	"govi/frontend/grid"
)

// The split-pane entry points take grid cells from the host too (D440): a
// drag can leave the active pane, or the window, on any side. Coordinates
// are clamped into the active pane, so a drag left of a vertical split's
// right pane does not wrap into the line above.
func TestActivePaneOutOfRange(t *testing.T) {
	const huge, nhuge = math.MaxInt32, math.MinInt32
	for _, vertical := range []bool{false, true} {
		e := splitEngine(t, vertical)
		e.WithView(func(v engine.View) {
			for _, c := range []grid.Cell{
				{X: -1, Y: -1}, {X: nhuge, Y: nhuge}, {X: huge, Y: huge},
				{X: huge, Y: 0}, {X: 0, Y: huge}, {X: nhuge, Y: 14}, {X: 120, Y: 2},
			} {
				p := grid.LocateActive(v, c.X, c.Y)
				if p.Line < 1 || p.Line > 5 || p.Col < 0 || p.Col > 2 {
					t.Errorf("vertical=%v LocateActive(%v) = %+v, outside bbb.txt", vertical, c, p)
				}
				if p, ok := grid.ScreenToBufferActive(v, c.X, c.Y); ok && (p.Line < 1 || p.Line > 5) {
					t.Errorf("vertical=%v ScreenToBufferActive(%v) = %+v", vertical, c, p)
				}
				grid.PaneAt(v, 80, c.X, c.Y)
				sel := grid.ScreenSelection{A: c, B: grid.Cell{X: 1, Y: 23}}
				grid.SelectionEditRangeActive(v, sel)
				g := grid.Compose(v, 24, 80)
				grid.ApplyScreenLinearSelView(&g, v, 24, 80, &sel)
				grid.ApplyScreenSel(&g, &sel)
				_ = grid.ScreenLinearRangeText(g, sel)
				_ = grid.ScreenRangeText(g, sel)
			}
			for _, p := range []engine.Pos{{Line: -1}, {Line: math.MaxInt64}, {Line: 1, Col: huge}, {Line: 1, Col: nhuge}} {
				grid.CellOfActive(v, p)
			}
			for _, i := range []int{-1, 2, huge, nhuge} {
				if got := grid.PaneBelow(v, i); got != -1 {
					t.Errorf("PaneBelow(%d) = %d", i, got)
				}
				if got := grid.PaneRight(v, i); got != -1 {
					t.Errorf("PaneRight(%d) = %d", i, got)
				}
			}
		})
	}
	// Left of the right pane of a vertical split, on row 0: column 0 of
	// bbb.txt's line 1, not the end of some other row.
	e := splitEngine(t, true)
	e.WithView(func(v engine.View) {
		if p := grid.LocateActive(v, 5, 0); p != (engine.Pos{Line: 1, Col: 0}) {
			t.Errorf("LocateActive left of the pane = %+v, want line 1 col 0", p)
		}
	})
}
