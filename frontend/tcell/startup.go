package tcell

import (
	"fmt"
	"io"
	"os"

	"golang.org/x/term"

	"govi/engine"
)

// Output that ex writes before the full-screen display exists -- the errors
// of -c, EXINIT, .nexrc/.exrc and -w, and the message of a -c command that
// quits (-c wq) -- goes on nvi's ex screen. nvi starts that screen by moving
// the cursor to the last line of the terminal (cl/cl_screen.c cl_screen:
// "If doing an ex screen for ex mode, move to the last line on the screen"),
// and vi/vs_msg.c vs_msg then printf's each message there, so the text
// starts on the bottom row and scrolls up from it like any terminal output.
// The cursor-motion code is loaded only when standard input is a terminal
// (cl_ex_init), so a run with redirected input writes the text where the
// cursor already is.

// exScreenTTY reports whether ex output goes to a terminal it can position
// on: standard input and standard output are both terminals.
func exScreenTTY() bool {
	return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
}

// exScreenStart returns the code that moves the cursor to the start of the
// last row of a terminal rows high (nvi's cup to line O_LINES - 1), or ""
// when rows is not positive.
func exScreenStart(rows int) string {
	if rows <= 0 {
		return ""
	}
	return fmt.Sprintf("\x1b[%d;1H", rows)
}

// exScreenRows is the height for exScreenStart: the lines option, at most the
// terminal's own height, and 0 when the output is not a terminal, so nothing
// is moved.
func (t *Terminal) exScreenRows(lines int) int {
	if !t.isTTY() {
		return 0
	}
	_, h := t.Size()
	if lines > 0 {
		h = min(h, lines)
	}
	return h
}

// writeStartupLines writes the startup output lines to w on nvi's ex screen:
// from the last of rows terminal rows (none when rows is 0), error messages
// in standout.
func (t *Terminal) writeStartupLines(w io.Writer, rows int, lines []engine.ExLine) {
	io.WriteString(w, exScreenStart(rows))
	for _, o := range lines {
		t.printMsgLine(w, o.Text, o.Inverse)
	}
}

// StartupWrite writes lines before the screen starts
// (engine.TerminalRunner). Only the first call moves the cursor, so what a
// command run in between writes stays above the next lines, as in nvi (D631).
func (f *Frontend) StartupWrite(lines []engine.ExLine) {
	rows := 0
	if !f.startWrote {
		rows = f.term.exScreenRows(f.eng.IntOption("lines"))
	}
	f.startWrote = true
	f.term.writeStartupLines(f.term.out(), rows, lines)
}

// WriteStartupLines writes what a quitting -c command left to print (the
// "file: N lines, M characters" of -c wq) to w, the terminal's standard
// output, as nvi's ex screen does: starting on the terminal's last row, or on
// the last row of the size that the lines option, rows, gives.
// Nothing is written when there are no lines.
func (t *Terminal) WriteStartupLines(w io.Writer, rows int, lines []engine.ExLine) {
	if len(lines) == 0 {
		return
	}
	t.writeStartupLines(w, t.exScreenRows(rows), lines)
}
