package engine

import (
	"strings"
	"testing"
)

// TestViCountOverflow covers D030 (decided 2026-12-09: overflow is an
// error): a vi count too large for an int, or an operator count times its
// motion count too large, refuses the command with nvi's message (vi/vi.c
// v_count, "Number larger than ..."). The key that ends the digits goes with
// the refused command. Nothing wraps or saturates.
func TestViCountOverflow(t *testing.T) {
	const fx = "alpha beta gamma delta\nb2\nc3\nd4\ne5\n"
	const big = "99999999999999999999"
	for _, keys := range []string{
		big + "x",
		big + "j",
		big + "~",
		big + "d",
		big + "iX\x1b",
		big + ":",
		"9223372036854775808x", // one past the largest int
		"18446744073709551615x",
		"27670116110564327420x", // nvi misses this one: it wraps to a larger number
		"2d" + big + "j",
		"d" + big + "w",
		"4000000000d4000000000j", // the product does not fit
		"4000000000d4000000000d",
		"4000000000y4000000000y",
		"z" + big + ".",
		`"a` + big + "x",
	} {
		e, _, _ := newTestEngine(t, fx)
		drive(e, keys)
		if got := bufText(e); got != strings.TrimSuffix(fx, "\n") {
			t.Errorf("%q: text changed to %q", keys, got)
		}
		if e.scr.cursor.Line != 1 {
			t.Errorf("%q: cursor moved to line %d", keys, e.scr.cursor.Line)
		}
		if strings.Contains(keys, "\x1b") {
			continue // <escape> clears the message
		}
		if e.scr.msg != viCountOverflowMsg || e.scr.msgKind != MsgError {
			t.Errorf("%q: msg %q (%v), want %q", keys, e.scr.msg, e.scr.msgKind, viCountOverflowMsg)
		}
	}
	if viCountOverflowMsg != "Number larger than 9223372036854775807" {
		t.Errorf("message %q", viCountOverflowMsg)
	}

	// The largest count works; the command after a refused one starts clean.
	e, _, _ := newTestEngine(t, fx)
	drive(e, "9223372036854775807x")
	if got := bufText(e); !strings.HasPrefix(got, "\nb2") {
		t.Errorf("9223372036854775807x: text %q", got)
	}
	e, _, _ = newTestEngine(t, fx)
	drive(e, big+"xx")
	if got := bufText(e); !strings.HasPrefix(got, "lpha beta") {
		t.Errorf("%sxx: text %q", big, got)
	}
}

// TestExNumberOverflow covers D030 for ex: an address, an offset, the sum of
// the offsets or a command count too large for an int64 is nvi's "Address
// value overflow" (ex/ex.c ex_line and the "c" syntax: nget_slong,
// NADD_SLONG, NPFITS), also in a vi search line's offset. A count that fits
// but runs past the end of the file still stops at the last line (D080),
// and never wraps.
func TestExNumberOverflow(t *testing.T) {
	const fx = "a1\nb2\nc3\nd4\ne5\n"
	const big = "99999999999999999999"
	const max = "9223372036854775807"
	for _, keys := range []string{
		":" + big + "\r",
		":9223372036854775808\r",
		":1+" + big + "\r",
		":1-" + big + "\r",
		":.+" + max + "\r",
		":2+" + max + "\r",
		":" + max + "+1\r",
		":3 " + max + " " + max + "\r",
		":3-" + max + "-" + max + "\r",
		":2," + big + "d\r",
		":2;+" + big + "d\r",
		":2d " + big + "\r",
		":2d 9223372036854775808\r",
		":2ya " + big + "\r",
		":2j " + big + "\r",
		":2> " + big + "\r",
		":2p " + big + "\r",
		":2,3co " + big + "\r",
		":resize " + big + "\r",
		"/c/+" + big + "\r",
		"/c/+" + max + "\r",
		"/c/" + max + " " + max + "\r",
	} {
		e, _, _ := newTestEngine(t, fx)
		drive(e, keys)
		if got := bufText(e); got != strings.TrimSuffix(fx, "\n") {
			t.Errorf("%q: text changed to %q", keys, got)
		}
		if strings.TrimSuffix(e.scr.msg, ".") != "Address value overflow" {
			t.Errorf("%q: msg %q, want Address value overflow", keys, e.scr.msg)
		}
	}
	for _, c := range []struct{ keys, want string }{
		{":2d " + max + "\r", "a1"},
		{":2j " + max + "\r", "a1\nb2 c3 d4 e5"},
		{":2> " + max + "\r", "a1\n\tb2\n\tc3\n\td4\n\te5"},
		{":2,3d " + max + "\r", "a1\nb2"},
	} {
		e, _, _ := newTestEngine(t, fx)
		drive(e, c.keys)
		if got := bufText(e); got != c.want {
			t.Errorf("%q: text %q, want %q", c.keys, got, c.want)
		}
	}
}
