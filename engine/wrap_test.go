package engine

import (
	"strings"
	"testing"
)

func TestScreenLines(t *testing.T) {
	e, _, _ := newTestEngine(t, strings.Repeat("x", 25)+"\nshort\n")
	e.Resize(10, 10) // 10 text columns, no number gutter
	if got := e.scr.screenLines(1); got != 3 {
		t.Fatalf("screenLines(25-col line @ w=10) = %d, want 3", got)
	}
	if got := e.scr.screenLines(2); got != 1 {
		t.Fatalf("screenLines(short) = %d, want 1", got)
	}
}

func TestScrollAccountsForWrap(t *testing.T) {
	// Five lines, each 25 cols, on a 10-col x 4-row screen: each line takes 3
	// screen rows, so only one full line fits at a time.
	var b strings.Builder
	for i := 0; i < 5; i++ {
		b.WriteString(strings.Repeat("abcde", 5)) // 25 cols
		b.WriteByte('\n')
	}
	e, _, _ := newTestEngine(t, b.String())
	e.Resize(4, 10)

	drive(e, "G") // jump to last line
	if e.scr.cursor.Line != 5 {
		t.Fatalf("G -> line %d", e.scr.cursor.Line)
	}
	// nvi puts the last row of the file on the bottom row (vs_sm_fill
	// P_BOTTOM), so the screen starts with the last two rows of line 4.
	if e.scr.top != 4 || e.scr.topSub != 1 {
		t.Fatalf("after G, top = %d/%d, want 4/1 (wrap-aware scroll)", e.scr.top, e.scr.topSub)
	}

	drive(e, "gg") // there is no gg; use 1G
	drive(e, "1G")
	if e.scr.top != 1 {
		t.Fatalf("after 1G, top = %d, want 1", e.scr.top)
	}
}

func TestWrapWithTabs(t *testing.T) {
	// A tab expands to the tabstop; ensure display width (not rune count) drives
	// wrapping.
	// On a 10-column screen nvi cuts the second tab at the right margin
	// and starts the third at column 0 of the next row (D217): 8 + 2 on
	// the first row, 8 + 1 on the second.
	e, _, _ := newTestEngine(t, "\t\t\tx\n")
	e.Resize(10, 10)
	if got := e.scr.displayWidth(1); got != 19 {
		t.Fatalf("displayWidth(3 tabs + x) = %d, want 19", got)
	}
	if got := e.scr.screenLines(1); got != 2 {
		t.Fatalf("screenLines = %d, want 2", got)
	}
}
