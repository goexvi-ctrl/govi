package engine

import (
	"slices"
	"strings"
	"testing"
)

// inputRows returns what each map row of the screen shows, "~" for a row past
// the end of the file, as View.Line gives it to a frontend.
func inputRows(e *Engine) []string {
	s := e.scr
	v := view{s: s}
	var rows []string
	for _, a := range s.smap() {
		if !s.lineExists(a.lno) {
			rows = append(rows, "~")
			continue
		}
		cells := DisplayCells(v.Line(a.lno))
		if s.leftright() {
			cells = nil
			for _, g := range LeftRightLayout(v.Line(a.lno), s.leftCol, 8, s.cols, true) {
				cells = append(cells, g.Cells...)
			}
		}
		lo := min(a.sub*s.cols, len(cells))
		hi := min(lo+s.cols, len(cells))
		var b strings.Builder
		for _, c := range cells[lo:hi] {
			b.WriteRune(c.Rune)
		}
		rows = append(rows, strings.TrimRight(b.String(), " "))
	}
	return rows
}

// TestInputCursorRow checks that text typed up to the right margin has a
// blank row under it for the cursor, which pushes the next lines down and
// goes when the input ends (catalog D538). Every screen is nvi's.
func TestInputCursorRow(t *testing.T) {
	a20 := strings.Repeat("a", 20)
	x20, y20 := strings.Repeat("x", 20), strings.Repeat("y", 20)
	type step struct {
		keys     string
		rows     []string
		row, col int
	}
	cases := []struct {
		name    string
		content []string
		rows    int
		steps   []step
	}{
		{"middle of a file", []string{"1", "2"}, 6, []step{
			{"o" + a20, []string{"1", a20, "", "2", "~"}, 2, 0},
			{"b", []string{"1", a20, "b", "2", "~"}, 2, 1},
			{"\x1b", []string{"1", a20, "b", "2", "~"}, 2, 0},
		}},
		{"ended at the margin", []string{"1", "2"}, 6, []step{
			{"o" + a20, []string{"1", a20, "", "2", "~"}, 2, 0},
			{"\x1b", []string{"1", a20, "2", "~", "~"}, 1, 19},
		}},
		{"empty file", nil, 4, []step{
			{"i" + a20, []string{a20, "", "~"}, 1, 0},
			{"\x1b", []string{a20, "~", "~"}, 0, 19},
		}},
		{"A on a full row", []string{"1", a20, "3"}, 6, []step{
			{"jA", []string{"1", a20, "", "3", "~"}, 2, 0},
			{"\x1b", []string{"1", a20, "3", "~", "~"}, 1, 19},
		}},
		{"R past the end", []string{"1", "2"}, 5, []step{
			{"R" + a20, []string{a20, "", "2", "~"}, 1, 0},
		}},
		{"a tab to the margin", []string{"1", "2"}, 5, []step{
			{"o" + a20[:16] + "\t", []string{"1", a20[:16], "", "2"}, 2, 0},
		}},
		// nvi leaves the erased character on the third row (D056).
		{"backspace to the margin", []string{"1", "2"}, 6, []step{
			{"o" + a20 + "b\x7f", []string{"1", a20, "", "2", "~"}, 2, 0},
			{"\x7f", []string{"1", a20[:19], "2", "~", "~"}, 1, 19},
		}},
		{"insert before other text", []string{"b", "2"}, 5, []step{
			{"i" + a20[:19], []string{a20[:19] + "b", "2", "~", "~"}, 0, 19},
		}},
		// D226: with list the cell comes before the $.
		{"list", []string{"1", "2"}, 5, []step{
			{":set list\r", []string{"1$", "2$", "~", "~"}, 0, 0},
			{"A", []string{"1 $", "2$", "~", "~"}, 0, 1},
			{"x", []string{"1x $", "2$", "~", "~"}, 0, 2},
			{"\x1b", []string{"1x$", "2$", "~", "~"}, 0, 1},
			{"i", []string{"1x$", "2$", "~", "~"}, 0, 1},
			{"\x1bo", []string{"1x$", " $", "2$", "~"}, 1, 0},
			{"\x16", []string{"1x$", "^ $", "2$", "~"}, 1, 0},
			{"\x01\x7f", []string{"1x$", " $", "2$", "~"}, 1, 0},
			{a20[:18], []string{"1x$", a20[:18] + " $", "2$", "~"}, 1, 18},
			{"a", []string{"1x$", a20[:19], "$", "2$"}, 1, 19},
			{"\x1b", []string{"1x$", a20[:19] + "$", "2$", "~"}, 1, 18},
		}},
		{"list, ^V over a character", []string{"ab", "2"}, 5, []step{
			{":set list\r$R\x16", []string{"a^$", "2$", "~", "~"}, 0, 1},
			{"\x01", []string{"a^A $", "2$", "~", "~"}, 0, 3},
		}},
		{"list leftright", []string{"ab", ""}, 5, []step{
			{":set list leftright\rA", []string{"ab $", "$", "~", "~"}, 0, 2},
			{"\x1bjA", []string{"ab$", " $", "~", "~"}, 1, 0},
			{a20[:19], []string{"ab$", a20[:19], "~", "~"}, 1, 19},
		}},
		{"bottom of the screen", []string{"1", "2", "3", "4", "5"}, 4, []step{
			{"jjo" + a20, []string{"3", a20, ""}, 2, 0},
			{"\x1b", []string{"3", a20, "4"}, 1, 19},
		}},
		// D553: the cursor was on the status row.
		{"long lines at the bottom", []string{"1", "2", "3"}, 8, []step{
			{"Go" + strings.Repeat(x20, 7) + "xx", []string{x20, x20, x20, x20, x20, x20, "xx"}, 6, 2},
			{"\r" + y20 + y20, []string{x20, x20, x20, "xx", y20, y20, ""}, 6, 0},
			{"\x1b", []string{x20, x20, x20, x20, "xx", y20, y20}, 6, 19},
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := screenEngine(t, c.content, c.rows, 20)
			for _, st := range c.steps {
				keys(e, st.keys)
				if got := inputRows(e); !slices.Equal(got, st.rows) {
					t.Errorf("after %q:\n got %q\nwant %q", st.keys, got, st.rows)
				}
				s := e.scr
				cur := s.cursorRowAddr()
				row := slices.Index(s.smap(), cur)
				_, col := WrapCellPos(s.displayCursorColOf(s.cursor.Line, s.cursor.Col), s.cols, 0)
				if row != st.row || col != st.col {
					t.Errorf("after %q: cursor %d,%d, want %d,%d", st.keys, row, col, st.row, st.col)
				}
			}
		})
	}
}
