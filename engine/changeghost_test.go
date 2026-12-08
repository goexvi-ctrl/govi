package engine

import (
	"strings"
	"testing"
)

// shownLine is line lno as the frontends draw it.
func shownLine(e *Engine, lno int64) string {
	return string(view{e.scr}.Line(lno).Text)
}

// showMode is the showmode part of the status line ("*Change", "Insert").
func showMode(e *Engine) string {
	f := strings.Fields(view{e.scr}.statusLine())
	if len(f) == 0 {
		return ""
	}
	return f[len(f)-1]
}

// TestChangeEndMark: a change within one line keeps showing the changed text
// with a '$' on its last character until it is typed over, as nvi does
// (D150; vi/v_itxt.c v_change TXT_EMARK). The buffer itself is as before.
// Checked against the nvi oracle.
func TestChangeEndMark(t *testing.T) {
	for _, c := range []struct {
		keys, shown string
	}{
		{"cw", "ab$ def ghi"},
		{"cwX", "Xb$ def ghi"},
		{"cwXY", "XY$ def ghi"},
		{"cwXYZ", "XYZ def ghi"},
		{"c$", "abc def gh$"},
		{"C", "abc def gh$"},
		{"cl", "$bc def ghi"},
		{"s", "$bc def ghi"},
		{"3s", "ab$ def ghi"},
		{"c2w", "abc de$ ghi"},
		{"cfc", "ab$ def ghi"},
		{"cwXYZW\b\b\b", "X def ghi"}, // typed past the mark: it does not come back
		{"cwab\rc", "c def ghi"},      // <CR> drops the rest of the change
	} {
		e, _, _ := newTestEngine(t, "abc def ghi\nline2\n")
		drive(e, c.keys)
		lno := e.scr.cursor.Line
		if got := shownLine(e, lno); got != c.shown {
			t.Errorf("%q: shown %q, want %q", c.keys, got, c.shown)
		}
		drive(e, "\x1b")
		if got := shownLine(e, e.scr.cursor.Line); got != bufLine(e, e.scr.cursor.Line) {
			t.Errorf("%q<Esc>: shown %q, buffer %q", c.keys, got, bufLine(e, e.scr.cursor.Line))
		}
	}

	// The ^V placeholder types over the change too.
	e, _, _ := newTestEngine(t, "abc def ghi\n")
	drive(e, "cw")
	ctrl(e, 'v')
	if got, want := shownLine(e, 1), "^b$ def ghi"; got != want {
		t.Errorf("cw^V: shown %q, want %q", got, want)
	}

	// A <tab> or a control character at the end keeps its columns.
	e, _, _ = newTestEngine(t, "ab\tc\x01d\n")
	drive(e, "c3l")
	if got, want := shownLine(e, 1), "ab     $c\x01d"; got != want {
		t.Errorf("c3l over a tab: shown %q, want %q", got, want)
	}
	drive(e, "\x1b0fcc2l")
	if got, want := shownLine(e, 1), "c^$d"; got != want {
		t.Errorf("c2l over ^A: shown %q, want %q", got, want)
	}
}

func bufLine(e *Engine, lno int64) string { return string(e.scr.lineView(lno)) }

// TestShowModeModifiedDuringInput: showmode's "*" shows the file's state when
// the input began; text being typed is not yet in the file (nvi resolves it
// at the end, vi/v_txt.c txt_resolve). o, O, cc and S change the file first.
// Checked against the nvi oracle (D150).
func TestShowModeModifiedDuringInput(t *testing.T) {
	for _, c := range []struct{ keys, mode string }{
		{"3ia", "Insert"},
		{"i\x04", "Insert"},
		{"Axy", "Append"},
		{"cw", "Change"},
		{"cwX", "Change"},
		{"Rx", "Replace"},
		{"iab\rc", "Insert"},
		{"cc", "*Change"},
		{"S", "*Change"},
		{"o", "*Insert"},
		{"cj", "*Change"},
		{"x", "*Command"},
		{"xia", "*Insert"},
		{"cwX\x1b", "*Command"},
		{"ia\x1bu", "*Command"},
	} {
		e, _, _ := newTestEngine(t, "abc def ghi\nline2\nline3\n")
		e.RunEx("set showmode")
		drive(e, c.keys)
		if got := showMode(e); got != c.mode {
			t.Errorf("%q: showmode %q, want %q", c.keys, got, c.mode)
		}
	}
}
