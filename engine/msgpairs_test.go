package engine

import (
	"reflect"
	"strings"
	"testing"
)

// msgAndInverse is the status row's message and the parts of it shown in
// inverse video.
func msgAndInverse(e *Engine) (msg string, inv []string) {
	s := e.scr
	switch rs := []rune(s.msg); {
	case s.msgInv != nil && s.msgInvText == s.msg:
		for _, sp := range s.msgInv {
			inv = append(inv, string(rs[sp.Start:sp.End]))
		}
	case s.msgKind == MsgError:
		inv = []string{s.msg}
	}
	return s.msg, inv
}

// TestMapFailedMessagesD254: with verbose, a command's error and the report
// that the rest of a map was thrown away are two messages. Too long for one
// row, each has its own.
func TestMapFailedMessagesD254(t *testing.T) {
	const cmsg, flush = "No previous search pattern", "Vi command failed: mapped keys discarded"
	for _, cols := range []int{100, 60} {
		e, _, _ := newTestEngine(t, "a\nb\n")
		e.Resize(10, cols)
		drive(e, ":set verbose\r:map X nj\r")
		drive(e, "X")
		if cols == 100 {
			msg, inv := msgAndInverse(e)
			if want := cmsg + "; " + flush; msg != want || len(inv) != 2 || inv[0] != cmsg+";" || inv[1] != flush {
				t.Errorf("%d columns: %q, inverse %q", cols, msg, inv)
			}
			continue
		}
		if got := areaText(e); !reflect.DeepEqual(got, []string{cmsg + ".", flush}) {
			t.Errorf("%d columns: %q", cols, got)
		}
	}
}

// TestColonMapFailedNarrowD254: the keys of a map that a failed colon command
// has thrown away do not answer the prompt its long message waits at.
func TestColonMapFailedNarrowD254(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\n")
	e.Resize(23, 30)
	drive(e, ":map Q :1,40d\x16\rxx\r")
	drive(e, "Q")
	want := []string{"Illegal address: only 1 lines", "in the file."}
	if got := areaText(e); !reflect.DeepEqual(got, want) {
		t.Errorf("after the map: %q, want %q", got, want)
	}
	if got := bufText(e); got != "a" {
		t.Errorf("text %q", got)
	}
}

// TestEraseAtInsertStartD410: with verbose ^W and ^U at column 0 of the start
// of the insert say two things, ^H one; without it the bell rings once.
func TestEraseAtInsertStartD410(t *testing.T) {
	const first, second = "Already at the beginning of the insert", "No more characters to erase"
	for _, c := range []struct{ key, want string }{
		{"\x17", first + "; " + second},
		{"\x15", first + "; " + second},
		{"\x7f", first},
	} {
		e, fe, _ := newTestEngine(t, "a\n")
		e.Resize(10, 80)
		driveCtl(e, "i"+c.key)
		if fe.bells != 1 || e.scr.msg != "" {
			t.Errorf("%q: %d bells, message %q", c.key, fe.bells, e.scr.msg)
		}
		driveCtl(e, "\x1b:set verbose\ri"+c.key)
		if e.scr.msg != c.want || fe.bells != 1 {
			t.Errorf("%q, verbose: message %q, want %q", c.key, e.scr.msg, c.want)
		}
		driveCtl(e, "x")
		if e.scr.msg != "" {
			t.Errorf("%q: %q is still there after the next key", c.key, e.scr.msg)
		}
	}
}

// TestGotoPastEndD416: nG past the end of the file is the bell, and with
// verbose the message in place of it.
func TestGotoPastEndD416(t *testing.T) {
	for _, c := range []struct{ keys, want string }{
		{"9G", "Movement past the end-of-file"},
		{"d9G", "Movement past the end-of-file"},
		{"G9G", "Already at end-of-file"},
	} {
		e, fe, _ := newTestEngine(t, "a\nb\n")
		drive(e, c.keys)
		if e.scr.msg != "" || fe.bells != 1 {
			t.Errorf("%s: message %q, %d bells", c.keys, e.scr.msg, fe.bells)
		}
		drive(e, "1G:set verbose\r"+c.keys)
		if e.scr.msg != c.want || fe.bells != 1 {
			t.Errorf("%s, verbose: message %q, %d bells, want %q", c.keys, e.scr.msg, fe.bells-1, c.want)
		}
	}
}

// TestShellErrorLineBreakD543: a line break in a command shows as ^J in the
// message that it failed, and counts as two of its 20 characters.
func TestShellErrorLineBreakD543(t *testing.T) {
	for _, c := range []struct{ cmd, want string }{
		{"echo a \nb", "echo a ^Jb: exited with status 3"},
		{"\techo a \nb", "echo a ^Jb: exited with status 3"},
		{"echo abcdefghijkl\nmno", "echo abcdefghijkl^Jm ...: exited with status 3"},
	} {
		if got := bangErrorMsg(strings.TrimLeft(c.cmd, " \t"), &exitStatusError{3}); got != c.want {
			t.Errorf("%q: %q, want %q", c.cmd, got, c.want)
		}
	}
}
