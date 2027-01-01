package tcell

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	tc "github.com/gdamore/tcell/v2"
	"golang.org/x/term"
)

// Error messages written on the terminal outside the full-screen display (ex
// mode, the startup output, the continue prompt of a :!) are in standout, as
// nvi writes them: vi/vs_msg.c vs_msg puts an M_ERR message, with its
// newline, between the codes cl/cl_funcs.c cl_attr sends for SA_INVERSE.
// nvi loads those codes (smso and rmso) only when its standard input is a
// terminal (cl/cl_screen.c cl_ex_init), so a batch run gets none, and a
// terminal without them gets plain text. tcell's terminfo has no smso or
// rmso; its reverse-video and attributes-off codes do the same here.

var (
	standoutOnce            sync.Once
	standoutOn, standoutOff string
)

// standoutCodes returns the codes that start and end standout on the
// terminal, or "" when there are none or standard input is not a terminal.
func standoutCodes() (on, off string) {
	standoutOnce.Do(func() {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return
		}
		ti, err := tc.LookupTerminfo(os.Getenv("TERM"))
		if err != nil || ti == nil || ti.Reverse == "" || ti.AttrOff == "" {
			return
		}
		standoutOn, standoutOff = ti.Reverse, ti.AttrOff
	})
	return standoutOn, standoutOff
}

// writeStandout writes s to w in standout when the terminal has it.
func (t *Terminal) writeStandout(w io.Writer, s string) {
	on, off := t.standout()
	if on == "" {
		io.WriteString(w, s)
		return
	}
	io.WriteString(w, on+s+off)
}

// printMsgLine writes a line of ex output to w: an error message (inverse)
// in standout, newline included, as nvi does.
func (t *Terminal) printMsgLine(w io.Writer, s string, inverse bool) {
	if inverse {
		t.writeStandout(w, s+"\n")
		return
	}
	fmt.Fprintln(w, s)
}

// TermWriteStandout writes s on the terminal in standout
// (engine.TermStandout).
func (f *Frontend) TermWriteStandout(s string) {
	f.term.writeStandout(f.term.out(), s)
	f.setTermOpen(!strings.HasSuffix(s, "\n"))
}
