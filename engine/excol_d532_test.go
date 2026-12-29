package engine

import (
	"strings"
	"testing"
)

// D532: in ex mode an address with no command, or a <newline>, leaves the
// cursor in the address's column, and :vi goes from there to the next nonblank
// (nvi ex_pr, ex_visual.c). Checked against nvi, starting at line 3 column 5.
func TestExAddressColumn(t *testing.T) {
	const text = "the quick brown fox\n  jumps over (the) lazy dog.\nfoo.bar baz_qux  quux\n" +
		"(a b) {c d} [e f]\n\tfive e\nsix\n  seven e\n"
	for _, c := range []struct {
		cmds string
		want Pos
	}{
		{"-|vi", Pos{Line: 2, Col: 5}},
		{"+|vi", Pos{Line: 4, Col: 6}},
		{".|vi", Pos{Line: 3, Col: 5}},
		{"/e/|vi", Pos{Line: 4, Col: 13}},
		{"?e?|vi", Pos{Line: 2, Col: 16}},
		{"2|vi", Pos{Line: 2, Col: 2}},
		{"2p|vi", Pos{Line: 2, Col: 2}},
		{"$|vi", Pos{Line: 7, Col: 2}},
		{"/lazy/||vi", Pos{Line: 3, Col: 19}},
		{"/lazy/|6p|vi", Pos{Line: 6, Col: 0}},
		{"/lazy/,.|vi", Pos{Line: 3, Col: 5}},
		{"2vi", Pos{Line: 2, Col: 5}},
		{"/lazy/vi", Pos{Line: 2, Col: 5}},
		{"2vi .", Pos{Line: 2, Col: 2}},
	} {
		e, _, _ := newTestEngine(t, text)
		drive(e, "3G5lQ")
		for _, cmd := range strings.Split(c.cmds, "|") {
			e.ExFeedLine(cmd)
		}
		if e.ExActive() || e.scr.cursor != c.want {
			t.Errorf("%s: cursor %+v (ex %v), want %+v", c.cmds, e.scr.cursor, e.ExActive(), c.want)
		}
	}
}
