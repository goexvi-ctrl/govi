package tcell

import (
	"strings"
	"testing"

	tc "github.com/gdamore/tcell/v2"
)

func TestEventBytesCtrlJIsNewlineD482(t *testing.T) {
	// tcell delivers the tty's LF (ICRNL turns CR into LF) as Ctrl-J.
	ev := tc.NewEventKey(tc.KeyCtrlJ, 0, tc.ModCtrl)
	if got := string(eventBytes(ev)); got != "\n" {
		t.Fatalf("Ctrl-J bytes %q, want a newline", got)
	}
}

func TestPopAheadLineD482(t *testing.T) {
	line, rest, ok := popAheadLine([]byte("1p\r"))
	if !ok || line != "1p" || string(rest) != "" {
		t.Fatalf("1p: ok %v line %q rest %q", ok, line, rest)
	}
	line, rest, ok = popAheadLine([]byte(":1,2p\rvi\r"))
	if !ok || line != ":1,2p" || string(rest) != "vi\r" {
		t.Fatalf("first: ok %v line %q rest %q", ok, line, rest)
	}
	line, rest, ok = popAheadLine(rest)
	if !ok || line != "vi" || len(rest) != 0 {
		t.Fatalf("second: ok %v line %q rest %q", ok, line, rest)
	}
	line, rest, ok = popAheadLine([]byte("ab\r\ncd"))
	if !ok || line != "ab" || string(rest) != "cd" {
		t.Fatalf("crlf: ok %v line %q rest %q", ok, line, rest)
	}
	if _, rest, ok = popAheadLine([]byte("no-nl")); ok || string(rest) != "no-nl" {
		t.Fatalf("partial: ok %v rest %q", ok, rest)
	}
	if _, _, ok = popAheadLine(nil); ok {
		t.Fatal("empty reported a line")
	}
}

// D482: Q and the keys after it arrive as one burst. The keys are kept for
// the ex line reader; they are not fed to vi.
func TestProcessEventsTypeaheadD482(t *testing.T) {
	fe, eng, _, _ := setupCounting(t, "one\ntwo\nthree\n", 40, 8)
	events := make(chan []tc.Event)
	batch := []tc.Event{
		keyEv('Q'), keyEv('1'), keyEv('p'), tc.NewEventKey(tc.KeyEnter, 0, 0),
	}
	if fe.processEvents(events, batch) {
		t.Fatal("processEvents reported a closed channel")
	}
	if !eng.ExActive() {
		t.Fatal("Q did not enter ex mode")
	}
	if got := string(fe.exAhead); got != "1p\r" {
		t.Fatalf("typeahead %q, want %q", got, "1p\r")
	}
	if fe.batch != nil {
		t.Fatalf("batch still held: %d", len(fe.batch))
	}

	fe, eng, _, _ = setupCounting(t, "one\ntwo\nthree\n", 40, 8)
	batch = []tc.Event{keyEv('Q')}
	for _, r := range ":1,2p" {
		batch = append(batch, keyEv(r))
	}
	batch = append(batch, tc.NewEventKey(tc.KeyEnter, 0, 0))
	for _, r := range "vi" {
		batch = append(batch, keyEv(r))
	}
	batch = append(batch, tc.NewEventKey(tc.KeyEnter, 0, 0))
	fe.processEvents(events, batch)
	if got := string(fe.exAhead); got != ":1,2p\rvi\r" {
		t.Fatalf("D178 burst %q", got)
	}
	if !eng.ExActive() {
		t.Fatal("not in ex mode")
	}
}

// D485: a scripted ex command that fails ends the session after its message
// is reported with the script's line number.
func TestScriptedExFeedStopsD485(t *testing.T) {
	fe, eng, _, _ := setupCounting(t, "one\n", 40, 8)
	eng.SetScripted()
	eng.EnterEx()
	eng.SetScriptLine(1)
	lines, _ := fe.exFeedInterruptible(nil, "nosuch")
	if !eng.ScriptFailed() || !eng.ShouldQuit() {
		t.Fatalf("failed %v quit %v", eng.ScriptFailed(), eng.ShouldQuit())
	}
	if len(lines) != 1 || !strings.Contains(lines[0].Text, "script, 1:") {
		t.Fatalf("lines %+v", lines)
	}
	// -s at a terminal is not a script: the same failure does not stop it.
	fe, eng, _, _ = setupCounting(t, "one\n", 40, 8)
	eng.SetExSilent()
	eng.EnterEx()
	lines, _ = fe.exFeedInterruptible(nil, "nosuch")
	if eng.ScriptFailed() || eng.ShouldQuit() || eng.Scripted() {
		t.Fatal("silent session stopped")
	}
	if len(lines) != 1 || strings.Contains(lines[0].Text, "script,") {
		t.Fatalf("silent lines %+v", lines)
	}
}
