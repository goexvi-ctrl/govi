package engine

import (
	"strings"
	"testing"
)

// TestShiftBlankD527: the characters of :>> follow each other at once; with a
// blank between them it is a usage error and nothing is shifted, as in nvi.
func TestShiftBlankD527(t *testing.T) {
	for _, c := range []struct {
		cmd  string
		tabs int // of line 2, which starts with 3; -1: usage error
	}{
		{">", 4}, {">>", 5}, {">>>", 6}, {"<<", 1}, {"> 1", 4}, {">>1", 5}, {">> 1", 5}, {": >>", 5},
		{"> >", -1}, {"< <", -1}, {">> >", -1}, {"> > 2", -1}, {"2>\t>", -1}, {"> <", -1},
	} {
		e, _, _ := newTestEngine(t, "\t\t\ta\n\t\t\tb\n\t\t\tc\n")
		drive(e, "2G:"+c.cmd+"\r")
		usage := strings.HasPrefix(e.scr.msg, "Usage: [line [,line]] ")
		want := c.tabs
		if want < 0 {
			want = 3
		}
		if got := strings.Count(string(e.scr.lineRunes(2)), "\t"); got != want || usage != (c.tabs < 0) {
			t.Errorf(":%s: %d tabs, want %d; message %q", c.cmd, got, want, e.scr.msg)
		}
	}
}
