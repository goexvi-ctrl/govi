package engine

import "testing"

// TestExInputKeepsColumn covers D289: after :a, :i or :c typed from vi the
// cursor keeps its column, pulled back onto the new line when that is
// shorter (nvi ex/ex_append.c sets only sp->lno; vi/v_ex.c v_ex_done clamps
// sp->cno). Expected results are nvi's.
func TestExInputKeepsColumn(t *testing.T) {
	const fx = "alpha beta\ngamma\n"
	for _, c := range []struct {
		keys string
		line int64
		col  int
	}{
		{"w:2a\rx\r.\r\r", 3, 0},
		{"w:a\rx\r.\r\r", 2, 0},
		{"w:a\rxyzabcdefghijk\r.\r\r", 2, 6},
		{"w:i\rx\r.\r\r", 1, 0},
		{"w:2i\rxyz\r.\r\r", 2, 2},
		{"w:c\rxyzabcdefghijk\r.\r\r", 1, 6},
		{"w:2c\rx\r.\r\r", 2, 0},
		{"w:a\r.\r\r", 1, 6},
		{"w:c\r.\r\r", 1, 4},
		{"w:1,2c\r.\r\r", 1, 0},
	} {
		e, _, _ := newTestEngine(t, fx)
		drive(e, c.keys)
		curAt(t, e, c.line, c.col, c.keys)
	}
}
