package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// numberedEngine returns an engine on a 24x80 screen editing n lines
// "001".."nnn".
func numberedEngine(t *testing.T, n int) *Engine {
	t.Helper()
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "%03d\n", i)
	}
	e, _, _ := newTestEngine(t, b.String())
	e.Resize(23, 80)
	return e
}

func numbered(from, to int) []string {
	var out []string
	for i := from; i <= to; i++ {
		out = append(out, fmt.Sprintf("%03d", i))
	}
	return out
}

// page returns what the frontends draw for the message area.
func page(e *Engine) (lines []string, divider bool, prompt string) {
	v := view{e.scr}
	return v.PendingOutput(), v.PendingOutputFirst(), v.PendingOutputPrompt()
}

// D071: one line of ex output stays on the status row and nothing waits, so
// the next key is a vi command (nvi vs_ex_resolve: fewer than two lines).
func TestExOutputOneLineOnStatusRow(t *testing.T) {
	e, _, _ := newTestEngine(t, "a1\nb2\nc3\nd4\ne5\n")
	drive(e, ":3p\r")
	if lines, _, _ := page(e); lines != nil {
		t.Fatalf(":3p shows the overlay %q, want the line on the status row", lines)
	}
	if e.scr.msg != "c3" {
		t.Fatalf("msg = %q, want c3", e.scr.msg)
	}
	drive(e, "x")
	if got := string(e.scr.lineRunes(3)); got != "3" {
		t.Fatalf("x after :3p: line 3 = %q, want 3 (the key ran as a command)", got)
	}
	drive(e, ":nu\r")
	if e.scr.msg != "     3  3" {
		t.Fatalf(":nu msg = %q", e.scr.msg)
	}
}

// D071/D215: 2 to 22 lines of output on a 24-row screen show the divider,
// the lines and the "[: to enter more ex commands]" prompt.
func TestExOutputOverlay(t *testing.T) {
	e := numberedEngine(t, 30)
	drive(e, ":1,22p\r")
	lines, div, prompt := page(e)
	if !div || !slices.Equal(lines, numbered(1, 22)) || prompt != promptLastPage {
		t.Fatalf(":1,22p: divider %v lines %q prompt %q", div, lines, prompt)
	}
	drive(e, "x") // dismisses; does not run
	if lines, _, _ := page(e); lines != nil || string(e.scr.lineRunes(22)) != "022" {
		t.Fatalf("after the key: overlay %q, line 22 %q", lines, e.scr.lineRunes(22))
	}
}

// D215: more than 22 lines scroll like a teletype: the divider goes, every
// 23 lines wait at "[q to quit]", and the last screen shows the last 23
// lines (nvi vs_output / vs_scroll).
func TestExOutputScrolls(t *testing.T) {
	e := numberedEngine(t, 60)
	drive(e, ":1,23p\r")
	lines, div, prompt := page(e)
	if div || !slices.Equal(lines, numbered(1, 23)) || prompt != promptLastPage {
		t.Fatalf(":1,23p: divider %v lines %q prompt %q", div, lines, prompt)
	}
	drive(e, " ")

	drive(e, ":1,50p\r")
	lines, div, prompt = page(e)
	if div || !slices.Equal(lines, numbered(1, 23)) || prompt != promptMorePages {
		t.Fatalf(":1,50p page 1: divider %v lines %q prompt %q", div, lines, prompt)
	}
	drive(e, " ")
	lines, _, prompt = page(e)
	if !slices.Equal(lines, numbered(24, 46)) || prompt != promptMorePages {
		t.Fatalf(":1,50p page 2: lines %q prompt %q", lines, prompt)
	}
	drive(e, " ")
	lines, _, prompt = page(e)
	if !slices.Equal(lines, numbered(28, 50)) || prompt != promptLastPage {
		t.Fatalf(":1,50p last page: lines %q prompt %q", lines, prompt)
	}
	drive(e, " ")
	if lines, _, _ := page(e); lines != nil {
		t.Fatalf("output not dismissed: %q", lines)
	}

	// q at a "[q to quit]" prompt ends the output.
	drive(e, ":1,30p\rq")
	if lines, _, _ := page(e); lines != nil {
		t.Fatalf("q did not end the output: %q", lines)
	}
	if e.scr.cursor.Line != 30 {
		t.Fatalf("cursor line = %d, want 30", e.scr.cursor.Line)
	}
}

// ':' at the last prompt reads another ex command on the bottom row; the
// output stays above it and the new command's line and output scroll in
// below (nvi v_ex continuep).
func TestExOutputColonContinues(t *testing.T) {
	e, _, _ := newTestEngine(t, "a1\nb2\nc3\nd4\ne5\n")
	e.Resize(23, 80)
	drive(e, ":2,3p\r:")
	if e.scr.mode != ModeExColon {
		t.Fatalf("mode = %v, want the colon line", e.scr.mode)
	}
	lines, div, prompt := page(e)
	if !div || !slices.Equal(lines, []string{"b2", "c3"}) || prompt != "" {
		t.Fatalf("under the colon line: divider %v lines %q prompt %q", div, lines, prompt)
	}
	drive(e, "4p\r")
	lines, div, prompt = page(e)
	if !div || !slices.Equal(lines, []string{"b2", "c3", ":4p", "d4"}) || prompt != promptLastPage {
		t.Fatalf("after :4p: divider %v lines %q prompt %q", div, lines, prompt)
	}
	// Leaving the colon line empty ends it all without a wait.
	drive(e, ":\x7f")
	if lines, _, _ := page(e); lines != nil || e.scr.mode != ModeCommand {
		t.Fatalf("after an empty colon line: overlay %q mode %v", lines, e.scr.mode)
	}
}

// D196: a message wider than the screen is split at blanks over several
// lines and waits for a key (nvi vs_msg, vs_resolve), instead of being cut.
func TestLongMessageIsSplit(t *testing.T) {
	dir := t.TempDir()
	name := strings.Repeat("a", 50) + ".txt"
	if err := os.WriteFile(filepath.Join(dir, name), []byte("a1\nb2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e, _, _ := newTestEngine(t, "x\n")
	e.SetCwd(dir)
	drive(e, ":e "+name+"\r")
	e.Resize(11, 40)
	e.Input(KeyEvent{Rune: 'g', Mods: ModCtrl})
	lines, div, prompt := page(e)
	want := []string{"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "aaaaaaaaaaa.txt: unmodified: line 1 of", "2 [50%]"}
	if !div || !slices.Equal(lines, want) || prompt != promptContinue {
		t.Fatalf("^G: divider %v lines %q prompt %q", div, lines, prompt)
	}
	drive(e, "x") // taken by the prompt
	if got := string(e.scr.lineRunes(1)); got != "a1" {
		t.Fatalf("the key at the prompt ran: line 1 = %q", got)
	}
}

// D196: :wn shows the write's message and the next file's status line, on two
// lines with "Press any key to continue: " (nvi: vs_ex_resolve, then the
// status line in vs_resolve).
func TestWriteNextShowsBothMessages(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"a", "b"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(f+"1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	e, _, _ := newTestEngine(t, "x\n")
	e.Resize(23, 80)
	e.SetCwd(dir)
	drive(e, ":n a b\r")
	drive(e, "x:wn\r")
	lines, div, prompt := page(e)
	if !div || len(lines) != 2 || !strings.HasPrefix(lines[0], "a: 1 lines") ||
		!strings.HasPrefix(lines[1], "b: ") || prompt != promptContinue {
		t.Fatalf(":wn: divider %v lines %q prompt %q", div, lines, prompt)
	}
	drive(e, "x")
	if got := string(e.scr.lineRunes(1)); got != "b1" {
		t.Fatalf("the key at the prompt ran: line 1 = %q", got)
	}
}

// Messages from several errors are joined by "; " when they fit on a line,
// else each starts a line (nvi vs_msg).
func TestSeveralMessages(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	e.Resize(23, 80)
	drive(e, ":set ts=0 sw=0\r")
	lines, div, prompt := page(e)
	want := []string{"set: the ts option may never be set to 0.", "set: the sw option may never be set to 0."}
	if !div || !slices.Equal(lines, want) || prompt != promptLastPage {
		t.Fatalf("divider %v lines %q prompt %q", div, lines, prompt)
	}
}

// The new file's status line is cut from the front to fit, not split (nvi
// msgq_status MSTAT_TRUNCATE).
func TestStatusLineIsCut(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	e.Resize(23, 80)
	name := strings.Repeat("b", 90)
	e.SetCwd(t.TempDir())
	drive(e, ":e "+name+"\r")
	if lines, _, _ := page(e); lines != nil {
		t.Fatalf("status line split: %q", lines)
	}
	want := "... " + strings.Repeat("b", 56) + ": new file: line 1"
	if e.scr.msg != want {
		t.Fatalf("msg = %q, want %q", e.scr.msg, want)
	}
}

// Long output lines continue on the next row (nvi ex_prchars wraps at the
// screen width), and control characters show as ^X.
func TestExOutputWrapsLongLines(t *testing.T) {
	long := strings.Repeat("0123456789", 10)
	e, _, _ := newTestEngine(t, long+"\nshort\n")
	e.Resize(11, 40)
	drive(e, ":1,2p\r")
	lines, _, _ := page(e)
	want := []string{long[:40], long[40:80], long[80:], "short"}
	if !slices.Equal(lines, want) {
		t.Fatalf("lines %q, want %q", lines, want)
	}
	drive(e, " :1p\r")
	if lines, _, _ := page(e); len(lines) != 3 {
		t.Fatalf("one long line: %q, want it on 3 rows with a prompt", lines)
	}
}

// help fits one page; ':' at its prompt opens the colon line.
func TestPendingOutputColonOnLastPage(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	drive(e, ":help\r")
	for e.scr.pendingHasMorePages() {
		drive(e, " ")
	}
	drive(e, ":")
	if e.scr.mode != ModeExColon {
		t.Fatalf("mode = %v, want colon", e.scr.mode)
	}
}
