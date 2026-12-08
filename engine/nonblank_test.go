package engine

import (
	"strings"
	"testing"
)

// Cursor columns that nvi takes from nonblank() (common/util.c) or from its
// most-attractive column sp->rcm: D006, D034, D066, D076, D171.

func ctrlKey(e *Engine, r rune) { e.Input(KeyEvent{Rune: r, Mods: ModCtrl}) }

// TestStickyColumnAfterDC covers D006: D and C are d$ and c$, and the $ of an
// operator does not make j and k stick to the end of the line.
func TestStickyColumnAfterDC(t *testing.T) {
	const ab = "abc def\nxyz uvw\n"
	e, _, _ := newTestEngine(t, ab)
	drive(e, "wDj")
	curAt(t, e, 2, 3, "wDj")

	e, _, _ = newTestEngine(t, ab)
	drive(e, "wCX\x1bj")
	curAt(t, e, 2, 4, "wCX<Esc>j")

	viCase(t, "jwDkix", ab, "jwDkix\x1b", "abcx def\nxyz ")
	viCase(t, "wDj.", ab, "wDj.", "abc \nxyz")

	// $ itself still sticks.
	e, _, _ = newTestEngine(t, ab)
	drive(e, "w$j")
	curAt(t, e, 2, 6, "w$j")
}

// TestScrollPushedCursorColumn covers D034: a ^E or ^Y that pushes the cursor
// line moves the cursor to the desired column, which $ does not change (nvi
// vs_sm_up / vs_sm_down use sp->rcm; VM_RCM_SETLAST leaves it alone), and the
// z commands go to the first nonblank (v_z is VM_RCM_SETFNB).
func TestScrollPushedCursorColumn(t *testing.T) {
	text := strings.Repeat("abcdefghij\n", 100)
	e, _, _ := newTestEngine(t, text)
	drive(e, "$5")
	ctrlKey(e, 'e')
	curAt(t, e, 6, 0, "$5^E")
	drive(e, "j")
	curAt(t, e, 7, 9, "$5^E then j still sticks to the end")

	e, _, _ = newTestEngine(t, text)
	drive(e, "ll$30")
	ctrlKey(e, 'e')
	curAt(t, e, 31, 2, "ll$30^E")

	e, _, _ = newTestEngine(t, text)
	drive(e, "50Gll$30")
	ctrlKey(e, 'y')
	if e.scr.cursor.Col != 2 {
		t.Errorf("50Gll$30^Y: cursor %+v, want col 2", e.scr.cursor)
	}

	nums := numberedText(100)
	for _, k := range []string{"z\r", "z.", "z-", "z+", "z^", "10z\r"} {
		e, _, _ = newTestEngine(t, nums)
		drive(e, "30Gll"+k)
		if e.scr.cursor.Col != 0 {
			t.Errorf("30Gll%q: cursor %+v, want col 0", k, e.scr.cursor)
		}
	}
	e, _, _ = newTestEngine(t, "ab\n   \nef\n")
	drive(e, "jz.")
	curAt(t, e, 2, 2, "z. on an all-blank line")
}

// TestNonblankAllBlankLine covers D066: the first-nonblank motions stop on the
// last blank of a line that is only blanks (nvi nonblank()).
func TestNonblankAllBlankLine(t *testing.T) {
	const ws = "ab\n   \nef\n"
	for _, c := range []struct {
		keys string
		col  int
	}{
		{"+", 2}, {"\r", 2}, {"j_", 2}, {"G-", 2}, {"2G", 2}, {"jmak'a", 2},
		{"G?ab?+1\r", 2}, {":2\r", 2}, {"2GD", 1},
	} {
		e, _, _ := newTestEngine(t, ws)
		drive(e, c.keys)
		curAt(t, e, 2, c.col, c.keys)
	}
	// Startup on an all-blank first line.
	e, _, _ := newTestEngine(t, "   \nab\n")
	curAt(t, e, 1, 2, "startup on an all-blank line")
}

// TestColonAddressCurrentLine covers D076: a bare address moves the cursor
// only when the line changes (nvi ex/ex.c "IF THE LINE CHANGES").
func TestColonAddressCurrentLine(t *testing.T) {
	const f = "alpha beta\n  gamma delta\nthree\n"
	for _, c := range []struct {
		keys      string
		line      int64
		col       int
		statement string
	}{
		{"jllll:2\r", 2, 4, ":2 on line 2"},
		{"j$:2\r", 2, 12, ":2 at the end of line 2"},
		{"j$:.\r", 2, 12, ":."},
		{"j$:+0\r", 2, 12, ":+0"},
		{"ll:1\r", 1, 2, ":1 on line 1"},
		{"j$:2;\r", 2, 0, ":2; (the ; sets the column to the address's 0)"},
		{"j$:3\r", 3, 0, ":3 from line 2"},
		{"G:2\r", 2, 2, ":2 from line 3"},
	} {
		e, _, _ := newTestEngine(t, f)
		drive(e, c.keys)
		curAt(t, e, c.line, c.col, c.statement)
	}
}

// TestStartupCursorFirstNonblank covers D171: a file opens on the first
// nonblank of line 1, which is also the desired column for j, also when the
// indent is a tab. Expected results are nvi's.
func TestStartupCursorFirstNonblank(t *testing.T) {
	e, _, _ := newTestEngine(t, "  abc def\nxyz\n")
	curAt(t, e, 1, 2, "startup")
	drive(e, "j")
	curAt(t, e, 2, 2, "startup then j")

	viCase(t, "startup x", "  abc def\n", "x", "  bc def")

	e, _, _ = newTestEngine(t, "\tabc def\nxxxxxxxxxxxx\n")
	curAt(t, e, 1, 1, "tab-indented startup")
	drive(e, "j")
	curAt(t, e, 2, 8, "tab-indented startup then j")
	viCase(t, "tab startup x", "\tabc def\n", "x", "\tbc def")
}
