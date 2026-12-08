package grid_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"govi/engine"
	"govi/frontend/grid"
)

// TestComposeTopSub draws a screen that starts inside a wrapped line (nvi
// HMAP->soff > 1): j$ on a line taller than the screen shows its last rows,
// with the cursor on a text row, as nvi does (catalog D216).
func TestComposeTopSub(t *testing.T) {
	abc := strings.Repeat("abcdefghi ", 20)
	path := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(path, []byte("1\n"+abc+"\n3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := engine.New(noopFrontend{}, engine.Options{})
	if err := e.Open(path); err != nil {
		t.Fatal(err)
	}
	e.Resize(4, 20)
	feed(e, "j$")
	var vp engine.Viewport
	e.WithView(func(v engine.View) { vp = v.Viewport() })
	if vp.Top != 2 || vp.TopSub != 6 {
		t.Fatalf("viewport top %d/%d, want 2/6", vp.Top, vp.TopSub)
	}
	g := compose(e, 5, 20)
	for y := 0; y < 4; y++ {
		if got := row(&g, y); got != "abcdefghi abcdefghi" {
			t.Errorf("row %d = %q", y, got)
		}
	}
	if !g.CursorVisible || g.CursorX != 19 || g.CursorY != 3 {
		t.Errorf("cursor (%d,%d) vis=%v, want (19,3)", g.CursorX, g.CursorY, g.CursorVisible)
	}
	var cx, cy int
	var vis bool
	var at engine.Pos
	e.WithView(func(v engine.View) {
		cx, cy, vis = grid.CellOf(v, 5, 20, engine.Pos{Line: 2, Col: 199})
		at = grid.Locate(v, 5, 20, 0, 0)
	})
	if !vis || cx != 19 || cy != 3 {
		t.Errorf("CellOf = (%d,%d) %v, want (19,3)", cx, cy, vis)
	}
	if at != (engine.Pos{Line: 2, Col: 120}) {
		t.Errorf("Locate(0,0) = %+v, want line 2 col 120", at)
	}
}
