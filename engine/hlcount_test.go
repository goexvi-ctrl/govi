package engine

import (
	"fmt"
	"strings"
	"testing"
)

// TestHLCountFailsLikeNvi covers D065's H and L keys: a count that runs
// past the screen, or past the end of the file on it, fails with the bell
// and no movement, bare or as an operator target, as in nvi
// (vi/vs_smap.c vs_sm_position, "Historically, an invalid count to the H
// command failed"). It does not clamp to the last row. Expected results are
// nvi's on a 10-row terminal.
func TestHLCountFailsLikeNvi(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 100; i++ {
		fmt.Fprintf(&b, "%d\n", i)
	}
	six := "a b\nc d\ne f\ng h\ni j\nk l\n"
	for _, c := range []struct {
		file, keys string
		bells      int
		line       int64
		lines      int64
	}{
		{b.String(), "50H", 1, 1, 100},
		{b.String(), "24H", 1, 1, 100},
		{b.String(), "11H", 1, 1, 100},
		{b.String(), "10L", 1, 1, 100},
		{b.String(), "d50H", 1, 1, 100},
		{b.String(), "d11H", 1, 1, 100},
		{b.String(), "d10L", 1, 1, 100},
		{b.String(), "y11H", 1, 1, 100},
		{b.String(), "9H", 0, 9, 100},
		{b.String(), "9L", 0, 1, 100},
		{six, "9H", 1, 1, 6},
		{six, "7H", 1, 1, 6},
		{six, "d7H", 1, 1, 6},
		{six, "6H", 0, 6, 6},
		{six, "9L", 1, 1, 6},
		{"ab\ncd\nef\n", "l4H", 1, 1, 3},
		{"ab\ncd\nef\n", "l4L", 1, 1, 3},
	} {
		e, fe, _ := newTestEngine(t, c.file)
		e.Resize(9, 40) // the 10-row terminal of the oracle runs
		drive(e, c.keys)
		if fe.bells != c.bells || e.scr.cursor.Line != c.line || e.scr.lineCount() != c.lines {
			t.Errorf("%q: %d bells, line %d of %d; want %d, line %d of %d", c.keys,
				fe.bells, e.scr.cursor.Line, e.scr.lineCount(), c.bells, c.line, c.lines)
		}
	}
}
