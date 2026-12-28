package engine

import (
	"fmt"
	"strings"
	"testing"
)

// paneCols is the layout as "coff+cols" for each displayed screen, the active
// one marked with *.
func paneCols(e *Engine) string {
	var b []string
	for _, s := range e.screens {
		m := ""
		if s == e.scr {
			m = "*"
		}
		b = append(b, fmt.Sprintf("%s%d+%d", m, s.coff, s.cols))
	}
	return strings.Join(b, " ")
}

// D598: :vresize sets, grows and shrinks the width of the current screen.
func TestVresize(t *testing.T) {
	for _, left := range []bool{false, true} {
		e, _, _ := twoFileVsplit(t)
		if left {
			keys(e, "\x17")
		}
		for _, c := range []struct{ cmd, right, left string }{
			{"vresize +5", "0+35 *36+44", "*0+45 46+34"},
			{"vresize -5", "0+40 *41+39", "*0+40 41+39"},
			{"vr 30", "0+49 *50+30", "*0+30 31+49"},
			{"vresize 50", "0+29 *30+50", "*0+50 51+29"},
			{"vresize 50", "0+29 *30+50", "*0+50 51+29"},
			{"vres +9", "0+20 *21+59", "*0+59 60+20"},
			{"vresize 20", "0+59 *60+20", "*0+20 21+59"},
		} {
			want := c.right
			if left {
				want = c.left
			}
			keys(e, ":"+c.cmd+"\r")
			if got := paneCols(e); got != want {
				t.Fatalf("left %v, :%s: %s, want %s", left, c.cmd, got, want)
			}
		}
	}
}

// Of three screens the middle one grows into the right and shrinks to the
// left, as :resize takes from below and gives to above; it takes from the left
// when the right has no room.
func TestVresizeThree(t *testing.T) {
	e, _, b := twoFileVsplit(t)
	e.Resize(23, 163)
	keys(e, ":vresize 107\r")
	if err := e.vsplitNewScreen(b); err != nil {
		t.Fatal(err)
	}
	e.setCur(1)
	for _, c := range []struct{ cmd, want string }{
		{"", "0+55 *56+53 110+53"},
		{"vresize +10", "0+55 *56+63 120+43"},
		{"vresize -10", "0+65 *66+53 120+43"},
		{"vresize +30", "0+35 *36+83 120+43"},
	} {
		if c.cmd != "" {
			keys(e, ":"+c.cmd+"\r")
		}
		if got := paneCols(e); got != c.want {
			t.Fatalf(":%s: %s, want %s", c.cmd, got, c.want)
		}
	}
}

// Beside a column of several screens the whole divider moves.
func TestVresizeAcrossHsplit(t *testing.T) {
	e, _, b := twoFileVsplit(t)
	if err := e.editNewScreen(b); err != nil {
		t.Fatal(err)
	}
	keys(e, ":vresize -4\r")
	if got := paneCols(e); got != "0+44 45+35 *45+35" {
		t.Fatalf("from the lower right screen: %s", got)
	}
	e.setCur(0)
	keys(e, ":vresize 30\r")
	if got := paneCols(e); got != "*0+30 31+49 31+49" {
		t.Fatalf("from the left screen: %s", got)
	}
}

// A refused :vresize changes nothing, and rings the bell as :resize does.
func TestVresizeErrors(t *testing.T) {
	e, _, _ := twoFileVsplit(t)
	e.Resize(23, 400) // room for the messages, and the file's name
	fe := e.fe.(bellCounter).Frontend.(*captureFrontend)
	layout := paneCols(e)
	bells := fe.bells
	keys(e, ":vresize +399\r")
	if e.scr.msg != "" || fe.bells != bells+1 {
		t.Errorf("+399: %q, %d bells", e.scr.msg, fe.bells-bells)
	}
	keys(e, ":set verbose\r")
	for _, c := range []struct{ cmd, want string }{
		{"vresize +399", "The screen can only shrink to 20 columns."},
		{"vresize 19", "The screen can only shrink to 20 columns."},
		{"vresize -399", "The screen can only shrink to 20 columns."},
		{"vresize 0", "Count may not be zero."},
		{"vresize", "Usage: vr[esize] [+-]columns."},
		{"vresize x", "Usage: vr[esize] [+-]columns."},
		{"1vresize 9", "Usage: vr[esize] [+-]columns."},
		{"vresize 99999999999999999999", "Address value overflow."},
	} {
		keys(e, ":"+c.cmd+"\r")
		if e.scr.msg != c.want {
			t.Errorf(":%s: %q, want %q", c.cmd, e.scr.msg, c.want)
		}
		if got := paneCols(e); got != layout {
			t.Fatalf(":%s changed the layout: %s", c.cmd, got)
		}
	}
	keys(e, "\x17:set verbose\r") // each screen has its own
	keys(e, ":vresize +399\r")
	if e.scr.msg != "The screen cannot grow." {
		t.Errorf("left +399: %q", e.scr.msg)
	}
	keys(e, ":q\r")
	for cmd, want := range map[string]string{"+1": "The screen cannot grow.", "-1": "The screen cannot shrink."} {
		keys(e, ":vresize "+cmd+"\r")
		if e.scr.msg != want {
			t.Errorf("one screen, %s: %q, want %q", cmd, e.scr.msg, want)
		}
	}
}

// The height is the same, so ^D keeps its size.
func TestVresizeKeepsScroll(t *testing.T) {
	e, _, _ := twoFileVsplit(t)
	e.scr.defScroll = 5
	keys(e, ":vresize +5\r")
	if e.scr.defScroll != 5 {
		t.Fatalf("defScroll = %d", e.scr.defScroll)
	}
}
