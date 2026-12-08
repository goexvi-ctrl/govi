package engine

import "testing"

// TestReplaceCountPastEnd covers D021: nvi's r (vi/v_replace.c v_replace)
// fails before it reads the replacement character when the line is empty or
// the count runs past the end of the line, so the next key runs as a command;
// and <escape> for the character cancels the command with its count, so the
// count does not carry over. Expected results are nvi's.
func TestReplaceCountPastEnd(t *testing.T) {
	const text6 = "alpha beta gamma delta\nthree four five six\nseven\neight\nnine\nten\n"
	for _, c := range []struct {
		name, initial, keys, want string
		col                       int
	}{
		{"99rx", "abc def\nxyz uvw\n", "99rx", "bc def\nxyz uvw", 0},
		{"$2rx", "abc def\nxyz uvw\n", "$2rx", "abc de\nxyz uvw", 5},
		{"l22rx", text6, "l22rx", "apha beta gamma delta\nthree four five six\nseven\neight\nnine\nten", 1},
		{"20rx", insmapF, "20rx", "lpha beta gamma\n\tindented line\n  two spaces\nlast", 0},
		{"exact fit", insmapF, "16rx", "xxxxxxxxxxxxxxxx\n\tindented line\n  two spaces\nlast", 15},
		{"3r<Esc>x", insmapF, "3r\x1bx", "lpha beta gamma\n\tindented line\n  two spaces\nlast", 0},
		{"3f<Esc>x", insmapF, "3f\x1bx", "lpha beta gamma\n\tindented line\n  two spaces\nlast", 0},
		{"df<Esc>x", insmapF, "df\x1bx", "lpha beta gamma\n\tindented line\n  two spaces\nlast", 0},
		{"empty line", "\nab\n", "rxj", "\nab", 0},
		// '.' repeats the failing r: nothing happens, and the recorded
		// character is not run as a command.
		{"3rx $5.", insmapF, "3rx$5.", "xxxha beta gamma\n\tindented line\n  two spaces\nlast", 15},
	} {
		e, _, _ := newTestEngine(t, c.initial)
		drive(e, c.keys)
		if got := bufText(e); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
		curAt(t, e, e.scr.cursor.Line, c.col, c.name)
	}
}
