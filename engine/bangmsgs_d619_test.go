package engine

import (
	"strings"
	"testing"
)

// D619: what the commands before a :!cmd on the line said and printed comes
// above the command's output, in the terminal and with bangcapture (nvi loses
// it when it leaves the vi screen).
func TestBangAfterMessages(t *testing.T) {
	for _, tt := range []struct{ line, want string }{
		{"w|!echo hi", "2 lines, 8 characters\nhi\nPress"},
		{"1,2p|!echo hi", "<leave>\nabc\ndef\nhi\nPress"},
		{"1p|w|!echo hi", "2 lines, 8 characters\nhi\nPress"},
		{"1p|w|!echo hi", "<leave>\nabc\n"},
	} {
		e, fe, _ := newTermStubEngine(t, "abc\ndef\n")
		drive(e, ":"+tt.line+"\r")
		if got := fe.tr.String(); !strings.Contains(got, tt.want) || strings.Count(got, "characters") > 1 {
			t.Errorf("%q: terminal %q, want %q in it", tt.line, got, tt.want)
		}
	}

	e, _, _ := newTestEngine(t, "abc\ndef\n")
	e.exExecute("set bangcapture shell=/bin/sh")
	drive(e, ":w|!echo hi\r")
	lines, _, _ := page(e)
	msg, out := -1, -1
	for i, l := range lines {
		if strings.Contains(l, "8 characters.") {
			msg = i
		} else if l == "hi" {
			out = i
		}
	}
	if msg < 0 || out != msg+1 {
		t.Errorf("bangcapture: %q, want the write message above hi", lines)
	}
}
