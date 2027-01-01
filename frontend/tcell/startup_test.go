package tcell

import (
	"bytes"
	"testing"

	"govi/engine"
)

// D323: the startup output (errors of -c, EXINIT, .nexrc/.exrc and -w, the
// message of -c wq) starts on the last row of the terminal and scrolls up
// from it, as nvi's ex screen does (cl/cl_screen.c cl_screen moves to line
// O_LINES - 1 before vs_msg prints); error lines stay in standout (D304).
func TestWriteStartupLinesFromLastRow(t *testing.T) {
	lines := []engine.ExLine{
		{Text: "-c option, 1: The zzz command is unknown", Inverse: true},
		{Text: "plain"},
	}
	on, off := standoutCodes()
	body := on + "-c option, 1: The zzz command is unknown\n" + off + "plain\n"

	var b bytes.Buffer
	(*Terminal)(nil).writeStartupLines(&b, 12, lines)
	if want := "\x1b[12;1H" + body; b.String() != want {
		t.Errorf("12 rows: got %q, want %q", b.String(), want)
	}

	// Not a terminal (rows 0): written where the cursor is, as nvi does
	// when its standard input is not a terminal (no cup, cl_ex_init).
	b.Reset()
	(*Terminal)(nil).writeStartupLines(&b, 0, lines)
	if b.String() != body {
		t.Errorf("no tty: got %q, want %q", b.String(), body)
	}
}

func TestExScreenStart(t *testing.T) {
	for rows, want := range map[int]string{24: "\x1b[24;1H", 1: "\x1b[1;1H", 0: "", -1: ""} {
		if got := exScreenStart(rows); got != want {
			t.Errorf("exScreenStart(%d) = %q, want %q", rows, got, want)
		}
	}
}

// WriteStartupLines (the -c wq exit path) writes nothing for no lines, and,
// with the test's standard streams not a terminal, the lines as they are.
func TestWriteStartupLinesExported(t *testing.T) {
	var b bytes.Buffer
	(*Terminal)(nil).WriteStartupLines(&b, 24, nil)
	if b.Len() != 0 {
		t.Errorf("no lines: wrote %q", b.String())
	}
	if exScreenTTY() {
		t.Skip("standard input and output are a terminal")
	}
	(*Terminal)(nil).WriteStartupLines(&b, 24, []engine.ExLine{{Text: "f: 1 line, 2 characters"}})
	if want := "f: 1 line, 2 characters\n"; b.String() != want {
		t.Errorf("got %q, want %q", b.String(), want)
	}
}
