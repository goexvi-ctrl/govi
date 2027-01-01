package tcell

import (
	"io"
	"os"

	tc "github.com/gdamore/tcell/v2"

	"govi/engine"
)

// busyOut and busyTTY are where ShowBusy writes when there is no screen to
// draw on, and whether that is a terminal; tests replace them.
var (
	busyOut io.Writer = os.Stdout
	busyTTY           = exScreenTTY
)

// ShowBusy makes the frontend an engine.BusyIndicator: it shows the engine's
// busy message at once, in the middle of a command, as nvi's vs_busy writes
// it on the last line and refreshes the screen (vi/vs_msg.c). The engine is
// still running, so nothing else is painted.
//
// With the full screen up the message goes on its bottom row, with the
// cursor after it; taking it down leaves the row to the paint that follows
// the command, which writes every cell again (present). Before the screen is
// up -- the files named on the command line are opened then -- in ex mode,
// and while the screen is set aside, it is written on the terminal's current
// line, and taken down by erasing that line. Output that is not a terminal
// gets nothing.
func (f *Frontend) ShowBusy(msg string) {
	if f.inited && !f.closed && !f.suspended && !f.termLeft {
		if msg == "" {
			return
		}
		w, h := f.scr.Size()
		if w <= 0 || h <= 0 {
			return
		}
		row := h - 1
		x := 0
		rs := []rune(msg)
		for i := 0; i < len(rs); {
			r := rs[i]
			cw := engine.GlyphWidth(r)
			if cw == 0 {
				i++
				continue
			}
			if x+cw > w {
				break
			}
			var comb []rune
			j := i + 1
			for j < len(rs) && engine.GlyphWidth(rs[j]) == 0 {
				comb = append(comb, rs[j])
				j++
			}
			f.scr.SetContent(x, row, r, comb, tc.StyleDefault)
			x += cw
			i = j
		}
		for c := x; c < w; c++ {
			f.scr.SetContent(c, row, ' ', nil, tc.StyleDefault)
		}
		f.scr.ShowCursor(min(x, w-1), row)
		f.scr.Show()
		return
	}
	out := busyOut
	if f.term != nil {
		out = f.term.Out
	} else if !busyTTY() {
		return
	}
	if msg == "" {
		// The line may also hold a "^C" the terminal echoed.
		io.WriteString(out, "\r\x1b[K")
		return
	}
	io.WriteString(out, "\r"+msg+"\x1b[K")
}
