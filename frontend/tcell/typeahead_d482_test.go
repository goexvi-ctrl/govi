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

// D618: a control key typed ahead is the byte the terminal sent, not an
// Escape.
func TestEventBytesControlKeys(t *testing.T) {
	for _, tt := range []struct {
		key  tc.Key
		want byte
	}{{tc.KeyCtrlD, 0x04}, {tc.KeyCtrlA, 0x01}, {tc.KeyCtrlZ, 0x1a}, {tc.KeyEnter, '\r'}, {tc.KeyEsc, 0x1b}, {tc.KeyTab, '\t'}} {
		if got := eventBytes(tc.NewEventKey(tt.key, 0, tc.ModCtrl)); string(got) != string([]byte{tt.want}) {
			t.Errorf("key %d: %q, want %q", tt.key, got, tt.want)
		}
	}
}

// The pieces the ex line reader cuts what was typed into: lines, and the text
// before each ^D (D482, D618). CR ends a line only in keys typed ahead of Q.
func TestCutTyped(t *testing.T) {
	const nl, eof = byte('\n'), byte(ctrlD)
	for _, tt := range []struct {
		in    string
		ahead bool
		text  string
		end   byte
		rest  string
	}{
		{"1p\r", true, "1p", nl, ""},
		{":1,2p\rvi\r", true, ":1,2p", nl, "vi\r"},
		{"ab\r\ncd", true, "ab", nl, "cd"},
		{"no-nl", true, "no-nl", 0, ""},
		{"", true, "", 0, ""},
		{"p\x04\x04\r", true, "p", eof, "\x04\r"},
		{"\x04\r", true, "", eof, "\r"},
		{"a\rb\n", false, "a\rb", nl, ""},
		{" \x04p\n", false, " ", eof, "p\n"},
	} {
		text, end, rest := cutTyped([]byte(tt.in), tt.ahead)
		if text != tt.text || end != tt.end || string(rest) != tt.rest {
			t.Errorf("cutTyped(%q, %v) = %q, %q, %q", tt.in, tt.ahead, text, end, rest)
		}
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
