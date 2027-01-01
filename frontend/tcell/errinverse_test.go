package tcell

import (
	"bytes"
	"strings"
	"testing"

	tc "github.com/gdamore/tcell/v2"

	"govi/engine"
)

// reverseMask returns, for row y of the simulation screen, a string with '^'
// under each cell in reverse video, trailing blanks trimmed.
func reverseMask(sim tc.SimulationScreen, y int) string {
	cells, w, _ := sim.GetContents()
	var b strings.Builder
	for x := 0; x < w; x++ {
		_, _, attr := cells[y*w+x].Style.Decompose()
		if attr&tc.AttrReverse != 0 {
			b.WriteByte('^')
		} else {
			b.WriteByte(' ')
		}
	}
	return strings.TrimRight(b.String(), " ")
}

func typeLine(eng *engine.Engine, s string) {
	for _, r := range s {
		eng.Input(engine.KeyEvent{Rune: r})
	}
	eng.Input(engine.KeyEvent{Key: engine.KeyEnter})
}

// D304: an error message on the status row is drawn in reverse video, the
// rest of the row normal (nvi vs_output: SA_INVERSE, then clrtoeol); in the
// output area an error line is, output lines are not. noinverseerrors turns
// it off.
func TestErrorInversePainted(t *testing.T) {
	eng, sim := setup(t, "a\nb\nc\n", 40, 10)
	typeLine(eng, ":zzz")
	rows := rowsOf(t, sim)
	if rows[9] != "The zzz command is unknown." {
		t.Fatalf("status row %q", rows[9])
	}
	if got, want := reverseMask(sim, 9), strings.Repeat("^", 27); got != want {
		t.Errorf("status row reverse %q, want %q", got, want)
	}

	typeLine(eng, ":1,2p|zzz")
	rows = rowsOf(t, sim)
	if rows[7] != "b" || rows[8] != "The zzz command is unknown." {
		t.Fatalf("rows %q", rows)
	}
	if reverseMask(sim, 7) != "" || reverseMask(sim, 8) != strings.Repeat("^", 27) {
		t.Errorf("output reverse %q, error reverse %q", reverseMask(sim, 7), reverseMask(sim, 8))
	}
	eng.Input(engine.KeyEvent{Rune: ' '})

	typeLine(eng, ":set noinverseerrors")
	typeLine(eng, ":zzz")
	if got := reverseMask(sim, 9); got != "" {
		t.Errorf("noinverseerrors: reverse %q", got)
	}
}

// In ex mode an error line is written between the standout codes, its
// newline inside them, as nvi writes it; with no codes (standard input not
// a terminal, as here) it is written plain.
func TestPrintMsgLine(t *testing.T) {
	var b bytes.Buffer
	(*Terminal)(nil).printMsgLine(&b, "out", false)
	(*Terminal)(nil).printMsgLine(&b, "Bad", true)
	on, off := standoutCodes()
	if want := "out\n" + on + "Bad\n" + off; b.String() != want {
		t.Errorf("got %q, want %q", b.String(), want)
	}
}
