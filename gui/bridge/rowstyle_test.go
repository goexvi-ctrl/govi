package main

import (
	"strings"
	"testing"
)

// GoviRowStyle tells an error message ('1') from the selection ('2') and from
// the standout text of a split screen ('3'), so that a host can draw each its
// own way: GoVi.app shows errors in inverse video whether or not something is
// selected.
func TestRowStyleKinds(t *testing.T) {
	h := as(GoviTopLine(0), bridgeEditor(t))
	ci := GoviRows(0)
	keys := func(s string) {
		for _, r := range s {
			GoviKeyRune(h, as(ci, int64(r)), 0)
		}
	}
	const cr, esc = "\r", "\x1b"
	style := func(y int64) string {
		GoviCompose(h, 24, 80)
		return goStr(GoviRowStyle(h, as(ci, y)))
	}
	check := func(what string, y int64, want string) {
		t.Helper()
		if got := style(y); got != want {
			t.Errorf("%s: row %d style %q, want %q (text %q)", what, y, got, want, goStr(GoviRowText(h, as(ci, y))))
		}
	}

	keys(":nosuch" + cr)
	GoviCompose(h, 24, 80)
	msg := strings.TrimRight(goStr(GoviRowText(h, 23)), " ")
	if !strings.Contains(msg, "nosuch") {
		t.Fatalf("status row %q, want the error", msg)
	}
	ones := func(n int) string { return strings.Repeat("1", n) }
	check("an error", 23, ones(len(msg)))
	check("the text", 0, "")

	GoviSetSelection(h, 1, 1, 0, 1, 5)
	check("a selection", 0, "22222")
	check("an error beside a selection", 23, ones(len(msg)))
	GoviSetSelection(h, 0, 0, 0, 0, 0)

	GoviSetScreenSelection(h, 1, 1, 0, 23, 3, 23)
	check("a selection over the error", 23, "2222"+ones(len(msg)-4))
	GoviSetScreenSelection(h, 0, 0, 0, 0, 0, 0)

	keys(":set noinverseerrors" + cr + ":nosuch" + cr)
	check("noinverseerrors", 23, "")

	keys(":set inverseerrors" + cr + esc + ":E" + cr)
	for _, y := range []int64{11, 23} {
		if got := style(y); got == "" || strings.Trim(got, "3") != "" {
			t.Errorf("split: row %d style %q, want only 3s", y, got)
		}
	}
	keys(":nosuch" + cr)
	found := false
	for y := int64(0); y < 24; y++ {
		if got := style(y); strings.Contains(got, "1") {
			found = true
			check("an error in a split screen", y, ones(len(msg)))
		}
	}
	if !found {
		t.Error("the error in a split screen is not marked")
	}
}
