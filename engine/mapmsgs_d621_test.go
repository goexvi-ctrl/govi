package engine

import (
	"strings"
	"testing"
)

// D621: messages the commands of a map leave stay until the map ends, joined
// with "; " while they fit on the status row, else on lines that wait for a
// key (nvi vi/vi.c: vs_resolve runs only when no mapped key waits).
func TestMapMessagesStay(t *testing.T) {
	const text = "l\nl\nl\nfour\nfive\nsix\nseven\neight\nnine\nten\n"
	line := func(n, pct string) string { return "f: unmodified: line " + n + " of 10 [" + pct + "%]" }
	for _, c := range []struct{ setup, rhs, want string }{
		{"", "\x07x", line("1", "10")},
		{"", "\x07jjx", line("1", "10")},
		{"", "\x07j\x07x", line("1", "10") + "; " + line("2", "20")},
		{"", ":f\rx", line("1", "10") + "."},
		{"", ":p\rj", "l"},
		{"", "!!cat;false\rj", "cat;false: exited with status 1"},
		{"", "\x07nx", line("1", "10") + "; No previous search pattern"},
		{"", "\x076ddx", "6 lines deleted"}, // the deleted lines moved the row away
		{"", "6dd\x07j", "f: modified: line 1 of 4 [25%]; 6 lines deleted"},
		// A prompt or text input takes the row.
		{"", "\x07:se nu\rx", ""},
		{"", "\x07ihi\x1bx", ""},
		// The report comes at the command that fails, not a key later.
		{"", "6ddj6ddj", "6 lines deleted"},
		{"", "6ddnj", "No previous search pattern; 6 lines deleted"},
	} {
		e, _, _ := newTestEngine(t, text)
		e.scr.name = "f"
		e.Resize(23, 80)
		e.scr.maps.command["X"] = c.rhs
		drive(e, c.setup+"X")
		if e.scr.msg != c.want || e.scr.marea != nil {
			t.Errorf("%q: message %q, want %q", c.rhs, e.scr.msg, c.want)
		}
		drive(e, "j")
		if e.scr.msg != "" {
			t.Errorf("%q: message %q after the next key, want none", c.rhs, e.scr.msg)
		}
	}
	// More than a row of them, or one after a finished line, waits.
	for rhs, want := range map[string][]string{
		"\x07j\x07j\x07x": {line("1", "10") + "; " + line("2", "20") + ".", line("3", "30")},
		":f\r\x07x":       {line("1", "10") + ".", line("1", "10")},
	} {
		e, _, _ := newTestEngine(t, text)
		e.scr.name = "f"
		e.Resize(23, 80)
		e.scr.maps.command["X"] = rhs
		drive(e, "X")
		lines, _, prompt := page(e)
		if got := strings.Join(lines, "\n"); !strings.HasSuffix(got, strings.Join(want, "\n")) || prompt == "" {
			t.Errorf("%q: page %q, prompt %q; want %q", rhs, lines, prompt, want)
		}
	}
	// While the map's last command waits for a key the messages stay too.
	e, _, _ := newTestEngine(t, text)
	e.scr.name = "f"
	e.Resize(23, 80)
	e.scr.maps.command["X"] = "\x07y"
	drive(e, "X")
	if got, _ := e.curView().Message(); got != line("1", "10") {
		t.Errorf("^Gy: row %q", got)
	}
	drive(e, "y")
	if e.scr.msg != line("1", "10") {
		t.Errorf("^Gyy: message %q", e.scr.msg)
	}
}
