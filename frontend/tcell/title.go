package tcell

import (
	"io"
	"os"
	"strings"
	"sync/atomic"

	tc "github.com/gdamore/tcell/v2"
)

// The windowname option puts the file's name in the terminal's title. tcell
// saves the title it finds on the terminal's title stack when the screen starts
// and takes it back when the screen is suspended or closed, so ^Z, :sh, Q and
// leaving the editor restore the old title, and it sends the current one again
// when the screen resumes.

// pushTitle and popTitle save the window title on the terminal's title stack
// and take it back (XTWINOPS 22 and 23, as tcell sends them).
const (
	pushTitle = "\x1b[22;2t"
	popTitle  = "\x1b[23;2t"
)

// titleSet is set while the terminal's title is ours, for emergencyRestore.
var titleSet atomic.Bool

// showTitle gives the terminal's window the title, or its old one back when
// title is "".
func (f *Frontend) showTitle(title string) {
	if title == f.title {
		return
	}
	f.title = title
	// tcell takes "$<...>" out of what it writes, as terminfo padding; an
	// empty padding between the two characters keeps them.
	f.scr.SetTitle(strings.ReplaceAll(title, "$<", "$$<><"))
	tty, ok := f.titleTty()
	if !ok {
		return
	}
	if f.term == nil {
		titleSet.Store(title != "")
	}
	if title == "" && os.Getenv("TCELL_ALTSCREEN") != "disable" {
		// The empty title sent above is what a terminal with no title stack
		// is left with. tcell takes the saved title back once more at the
		// end, so it is saved again.
		_, _ = io.WriteString(tty, popTitle+pushTitle)
	}
}

// titleTty returns the terminal to write title sequences to; ok is false when
// tcell sends it none (a TERM that is not like xterm, or a test's screen).
func (f *Frontend) titleTty() (tty tc.Tty, ok bool) {
	ti, err := tc.LookupTerminfo(f.term.getenv("TERM"))
	if err != nil || ti == nil || !(ti.XTermLike || strings.HasPrefix(ti.Name, "xterm")) {
		return nil, false
	}
	return f.scr.Tty()
}
