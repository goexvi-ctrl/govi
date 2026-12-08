package grid_test

import (
	"os"
	"path/filepath"
	"testing"

	"govi/engine"
	"govi/frontend/grid"
)

// openFold starts an engine on content with a rows x cols screen (the last
// row is the status line), runs keys, and composes the grid both frontends
// draw from.
func openFold(t *testing.T, content string, rows, cols int, keys string) grid.Grid {
	t.Helper()
	path := filepath.Join(t.TempDir(), "t")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	e := engine.New(noopFrontend{}, engine.Options{})
	if err := e.Open(path); err != nil {
		t.Fatal(err)
	}
	e.Resize(rows-1, cols)
	feed(e, keys)
	return compose(e, rows, cols)
}

func checkRows(t *testing.T, g *grid.Grid, want []string, cy, cx int) {
	t.Helper()
	for y, w := range want {
		if got := row(g, y); got != w {
			t.Errorf("row %d = %q, want %q", y, got, w)
		}
	}
	if g.CursorY != cy || g.CursorX != cx {
		t.Errorf("cursor = (%d,%d), want (%d,%d)", g.CursorY, g.CursorX, cy, cx)
	}
}

// TestTabCutAtMargin: a tab that reaches the right margin of a wrapped line
// is cut there, the next character starts at column 0 of the next row, and
// tab stops count from the start of each row, as nvi draws it (D217;
// vi/vs_line.c, vs_columns TAB_RESET). Checked against the nvi oracle.
func TestTabCutAtMargin(t *testing.T) {
	const tabs = "a\tb\tc\td\te\tf\tg\th\nx\n"
	g := openFold(t, tabs, 8, 20, "$")
	checkRows(t, &g, []string{
		"a       b       c",
		"d       e       f",
		"g       h",
		"x",
		"~",
	}, 2, 8)

	// A tabstop that does not divide the width.
	g = openFold(t, tabs, 8, 20, "G:set ts=12\r")
	checkRows(t, &g, []string{
		"a           b",
		"c           d",
		"e           f",
		"g           h",
		"x",
	}, 4, 0)

	// After a character wraps, the tab stops count from the new row.
	const long = "xxxxxxxxxxxxxxxxxxxxxxxxx\tyy\tzz\n"
	g = openFold(t, long, 6, 20, "fz")
	checkRows(t, &g, []string{
		"xxxxxxxxxxxxxxxxxxxx",
		"xxxxx   yy      zz",
	}, 1, 16)
	g = openFold(t, long, 6, 20, "30|")
	if g.CursorY != 1 || g.CursorX != 9 {
		t.Errorf("30| cursor = (%d,%d), want (1,9)", g.CursorY, g.CursorX)
	}
}

// TestTabstopWiderThanScreen: a tab wider than the screen fills the rest of
// its row and no more (D153). nvi draws "a", "b", an empty row and "c" with
// the cursor at (3,0) on $; it also leaves phantom blank rows after the line
// (vs_columns counts the whole tab), which govi does not copy.
func TestTabstopWiderThanScreen(t *testing.T) {
	g := openFold(t, "a\tb\t\tc\nzz\n", 8, 40, ":set ts=100\r$")
	checkRows(t, &g, []string{"a", "b", "", "c", "zz", "~"}, 3, 0)
}
