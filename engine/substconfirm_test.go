package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const confirmFix = "foo foo\nfoo\nbar foo\nzzz\nfoo end\n"

// statusRow is what the status row shows.
func statusRow(e *Engine) string {
	m, _ := e.curView().Message()
	return m
}

// TestSubstConfirmPromptRow (D385, D386): the vi question is written on the
// status row, not made a message, so the first one gets no period, and it
// goes when the session ends, also when the key that started the session
// ends it.
func TestSubstConfirmPromptRow(t *testing.T) {
	e, _, _ := newTestEngine(t, confirmFix)
	drive(e, ":%s/foo/X/gc\r")
	if got := statusRow(e); got != confirmPrompt {
		t.Errorf("first prompt %q, want %q", got, confirmPrompt)
	}
	if e.scr.msg != "" {
		t.Errorf("prompt left a message %q", e.scr.msg)
	}
	drive(e, "y")
	if got := statusRow(e); got != confirmPrompt {
		t.Errorf("second prompt %q", got)
	}
	for _, c := range []struct{ cmd, key string }{
		{":2s/foo/X/gc\r", "y"},
		{":2s/foo/X/gc\r", "n"},
		{":4,5s/foo/X/c\r", "y"},
		{":%s/zzz/X/c\r", "y"},
		{":%s/foo/X/gc 2\r", "y"},
	} {
		e, _, _ := newTestEngine(t, confirmFix)
		drive(e, c.cmd)
		if got := statusRow(e); got != confirmPrompt {
			t.Errorf("%q: prompt %q", c.cmd, got)
		}
		drive(e, c.key)
		if e.scr.subConfirm != nil {
			t.Fatalf("%q %q: session still open", c.cmd, c.key)
		}
		if got := statusRow(e); strings.Contains(got, "Confirm") {
			t.Errorf("%q %q: status row %q after the answer", c.cmd, c.key, got)
		}
	}
}

// TestGlobalSubstConfirm (D384): a :s with the c flag in a :g body asks
// about each candidate, as nvi's does; the :g goes on with its next line
// when the line's session is over, and the rest of the body runs after
// the session. The whole :g undoes as one change.
func TestGlobalSubstConfirm(t *testing.T) {
	e, _, _ := newTestEngine(t, confirmFix)
	drive(e, ":g/foo/s/foo/X/c\r")
	want := []struct {
		line int64
		col  int
		buf  string
	}{
		{2, 0, "X foo\nfoo\nbar foo\nzzz\nfoo end"},
		{3, 4, "X foo\nX\nbar foo\nzzz\nfoo end"},
		{5, 0, "X foo\nX\nbar X\nzzz\nfoo end"},
	}
	curAt(t, e, 1, 0, "first question")
	if got := bufText(e); got != strings.TrimSuffix(confirmFix, "\n") {
		t.Fatalf("buffer changed before an answer: %q", got)
	}
	for i, w := range want {
		drive(e, "y")
		if e.scr.subConfirm == nil {
			t.Fatalf("answer %d: session over", i+1)
		}
		curAt(t, e, w.line, w.col, "question")
		if got := bufText(e); got != w.buf {
			t.Fatalf("answer %d: buffer %q, want %q", i+1, got, w.buf)
		}
	}
	drive(e, "n")
	if e.scr.subConfirm != nil || e.inGlobal || e.scr.gMarks != nil {
		t.Fatalf("after the last answer: session %v, inGlobal %v", e.scr.subConfirm != nil, e.inGlobal)
	}
	curAt(t, e, 5, 0, "after the :g")
	drive(e, "u")
	if got := bufText(e); got != strings.TrimSuffix(confirmFix, "\n") {
		t.Errorf("one u: %q", got)
	}

	// Declining everything changes nothing; the later n keys are answers,
	// not searches.
	e, _, _ = newTestEngine(t, confirmFix)
	drive(e, ":g/foo/s/foo/X/gc\rnnnnn")
	if got := bufText(e); got != strings.TrimSuffix(confirmFix, "\n") || e.scr.subConfirm != nil {
		t.Errorf("n x5: buffer %q, open %v", got, e.scr.subConfirm != nil)
	}
	if got := statusRow(e); got != "" {
		t.Errorf("n x5: status row %q", got)
	}

	// The rest of the body runs on each line after its session.
	e, _, _ = newTestEngine(t, confirmFix)
	drive(e, ":g/foo/s/foo/X/c|s/$/!/\rynyn")
	if got := bufText(e); got != "X foo!\nfoo!\nbar X!\nzzz\nfoo end!" {
		t.Errorf("body after the session: %q", got)
	}

	// q stops the :g; what was accepted stays.
	e, _, _ = newTestEngine(t, confirmFix)
	drive(e, ":g/foo/s/foo/X/gc\ryq")
	if got := bufText(e); got != "X foo\nfoo\nbar foo\nzzz\nfoo end" {
		t.Errorf("q: buffer %q", got)
	}
	if e.scr.subConfirm != nil || e.inGlobal {
		t.Errorf("q: session %v, inGlobal %v", e.scr.subConfirm != nil, e.inGlobal)
	}
	if e.scr.msg != "Interrupted" {
		t.Errorf("q: msg %q, want Interrupted", e.scr.msg)
	}
	curAt(t, e, 1, 2, "after q")

	// :v asks the same way; a line split by the replacement is followed.
	e, _, _ = newTestEngine(t, confirmFix)
	drive(e, ":v/zzz/s/o/0/c\ryny")
	if got := bufText(e); got != "f0o foo\nfoo\nbar f0o\nzzz\nfoo end" {
		t.Errorf(":v: %q", got)
	}
	e, _, _ = newTestEngine(t, confirmFix)
	drive(e, ":g/foo/s/foo/A\x16\rB/c\rynyy")
	if got := bufText(e); got != "A\nB foo\nfoo\nbar A\nB\nzzz\nA\nB end" {
		t.Errorf("split: %q", got)
	}
}

// TestSubstConfirmBarRest: the commands after a :s///c on its line run when
// the session is over, as nvi runs them after the :s returns.
func TestSubstConfirmBarRest(t *testing.T) {
	e, _, _ := newTestEngine(t, confirmFix)
	drive(e, ":%s/zzz/Y/c|s/Y/W/\r")
	if got := statusRow(e); got != confirmPrompt {
		t.Fatalf("status row %q, want the question alone", got)
	}
	drive(e, "y")
	if got := bufText(e); got != "foo foo\nfoo\nbar foo\nW\nfoo end" {
		t.Errorf("buffer %q", got)
	}
	if got := statusRow(e); got != "" {
		t.Errorf("status row %q", got)
	}
}

// TestExModeSubstConfirm (D383): in ex mode (Q, -e) the line with the match
// is printed, then a ^ line under the match ending in "[ynq]", which the
// line host prints as the prompt; the answer is the first character of the
// next line. After the session the :s autoprints the line of the last
// change. q ends it with "Interrupted".
func TestExModeSubstConfirm(t *testing.T) {
	e, _, _ := newTestEngine(t, confirmFix)
	e.EnterEx()
	e.TakeMessage()
	steps := []struct {
		line   string
		out    []string
		prompt string
	}{
		{"%s/foo/X/gc", []string{"foo foo"}, "^^^[ynq]"},
		{"y", []string{"X foo"}, "  ^^^[ynq]"},
		{"n", []string{"foo"}, "^^^[ynq]"},
		{"yes", []string{"bar foo"}, "    ^^^[ynq]"},
		{"", []string{"foo end"}, "^^^[ynq]"},
		{"", []string{"X"}, ":"}, // autoprint
	}
	for _, s := range steps {
		got := exLineTexts(e.ExFeed(s.line))
		if !reflect.DeepEqual(got, s.out) {
			t.Fatalf("%q: out %q, want %q", s.line, got, s.out)
		}
		if p := e.ExPrompt(); p != s.prompt {
			t.Fatalf("%q: prompt %q, want %q", s.line, p, s.prompt)
		}
		if e.ExConfirming() != (s.prompt != ":") {
			t.Fatalf("%q: confirming %v", s.line, e.ExConfirming())
		}
	}
	if got := bufText(e); got != "X foo\nX\nbar foo\nzzz\nfoo end" {
		t.Errorf("buffer %q", got)
	}

	// q: the session ends, "Interrupted"; the change made stays.
	e, _, _ = newTestEngine(t, confirmFix)
	e.EnterEx()
	e.TakeMessage()
	e.ExFeed("%s/foo/X/gc")
	e.ExFeed("y")
	if got := e.ExFeed("q"); !reflect.DeepEqual(got, []ExLine{{"Interrupted", true}}) {
		t.Errorf("q: %+v", got)
	}
	if e.ExConfirming() || bufText(e) != "X foo\nfoo\nbar foo\nzzz\nfoo end" {
		t.Errorf("q: confirming %v, buffer %q", e.ExConfirming(), bufText(e))
	}

	// In a :g, the pending lines are discarded too (nvi ex_cmd).
	e, _, _ = newTestEngine(t, confirmFix)
	e.EnterEx()
	e.TakeMessage()
	e.ExFeed("g/foo/s/foo/X/c")
	e.ExFeed("y")
	want := []ExLine{{"Ex command failed: pending commands discarded", true}, {"Interrupted", true}}
	if got := e.ExFeed("q"); !reflect.DeepEqual(got, want) {
		t.Errorf(":g q: %+v", got)
	}

	// An interrupt at the question is q; the line host prints the result.
	e, _, _ = newTestEngine(t, confirmFix)
	e.EnterEx()
	e.TakeMessage()
	e.ExFeed("%s/foo/X/gc")
	if m := e.ExInterrupt(); m != "Interrupted" || e.ExConfirming() {
		t.Errorf("interrupt: %q, confirming %v", m, e.ExConfirming())
	}

	// A tty ^D at the start of the answer is discarded.
	e, _, _ = newTestEngine(t, confirmFix)
	e.EnterEx()
	e.TakeMessage()
	e.ExFeed("2s/foo/X/c")
	if !e.ExConfirmCtrlD() || !e.ExConfirming() {
		t.Fatal("^D ended the question")
	}
	e.ExFeed("y")
	if got := bufText(e); got != "foo foo\nX\nbar foo\nzzz\nfoo end" {
		t.Errorf("^D y: %q", got)
	}
	if e.ExConfirmCtrlD() {
		t.Error("^D taken with no question")
	}

	// The end of the input at a question fails the :s with no message.
	e, _, _ = newTestEngine(t, confirmFix)
	e.SetBatchMode()
	e.EnterEx()
	e.TakeMessage()
	if out, err := e.ExBatchLine("%s/foo/X/gc"); err != nil || !reflect.DeepEqual(out, []string{"foo foo"}) {
		t.Fatalf("batch: %q %v", out, err)
	}
	if out, err := e.ExConfirmEOF(); err != errQuiet || len(out) != 0 || e.ExConfirming() {
		t.Errorf("EOF: %q %v", out, err)
	}
}

// TestExModeSubstConfirmUndo (G-7): the undo bracket a session opens closes
// with it, so a later command is a change of its own.
func TestExModeSubstConfirmUndo(t *testing.T) {
	e, _, _ := newTestEngine(t, "aaa\nbbb\n")
	e.EnterEx()
	e.TakeMessage()
	e.ExFeed("1s/a/Z/c")
	e.ExFeed("y")
	if e.ExConfirming() || e.scr.log.Pending() {
		t.Fatalf("confirming %v, undo bracket open %v", e.ExConfirming(), e.scr.log.Pending())
	}
	e.ExFeed("2d")
	e.ExFeed("u")
	if got := bufText(e); got != "Zaa\nbbb" {
		t.Errorf("after u: %q", got)
	}
}

// TestExModeSubstConfirmKeys: ex mode driven by keys (the GUI's Q mode)
// edits the answer on the input line after the prompt; the transcript
// keeps the line, and the prompt with the answer.
func TestExModeSubstConfirmKeys(t *testing.T) {
	e, _, _ := newTestEngine(t, confirmFix)
	drive(e, "Q%s/foo/X/gc\r")
	if got := statusRow(e); got != "^^^[ynq]" {
		t.Fatalf("input line %q", got)
	}
	drive(e, "ye")
	if got := statusRow(e); got != "^^^[ynq]ye" {
		t.Fatalf("input line %q", got)
	}
	drive(e, "s\rn\rq\r")
	tr := strings.Join(e.scr.exTranscript, "|")
	if !strings.HasSuffix(tr, ":%s/foo/X/gc|foo foo|^^^[ynq]yes|X foo|  ^^^[ynq]n|foo|^^^[ynq]q|Interrupted") {
		t.Errorf("transcript %q", tr)
	}
	if e.scr.subConfirm != nil || bufText(e) != "X foo\nfoo\nbar foo\nzzz\nfoo end" {
		t.Errorf("open %v, buffer %q", e.scr.subConfirm != nil, bufText(e))
	}
	if got := statusRow(e); got != ":" {
		t.Errorf("input line after q %q", got)
	}
}

// TestConfirmMarker: the ^ line follows ex_scprint: a tab before the match
// is blanks to its tab stop, one in it is ^s; a control character takes
// its two columns; an empty match gets one ^; number moves it eight in.
func TestConfirmMarker(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	cases := []struct {
		in       string
		from, to int
		want     string
	}{
		{"foo foo", 4, 7, "    ^^^[ynq]"},
		{"\tfoo", 1, 4, "        ^^^[ynq]"},
		{"a\tb", 1, 2, " ^^^^^^^[ynq]"},
		{"\x01foo", 1, 4, "  ^^^[ynq]"},
		{"abc", 3, 3, "   ^[ynq]"},
		{"abc", 1, 1, " ^[ynq]"},
	}
	for _, c := range cases {
		if got := e.confirmMarker([]rune(c.in), c.from, c.to); got != c.want {
			t.Errorf("%q %d-%d: %q, want %q", c.in, c.from, c.to, got, c.want)
		}
	}
	if err := e.exExecute("set number"); err != nil {
		t.Fatal(err)
	}
	if got := e.confirmMarker([]rune("foo"), 0, 3); got != "        ^^^[ynq]" {
		t.Errorf("number: %q", got)
	}
}

// TestSubstConfirmSourceAt: the lines of a :source'd file or an :@ buffer
// after one that asks run when its session is over, as nvi asks inside the
// command; q stops the rest.
func TestSubstConfirmSourceAt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "so.vi")
	if err := os.WriteFile(path, []byte("%s/foo/X/c\n1s/$/!/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e, _, _ := newTestEngine(t, confirmFix)
	drive(e, ":so "+path+"\r")
	if got := bufText(e); got != strings.TrimSuffix(confirmFix, "\n") {
		t.Fatalf(":so ran on before the answers: %q", got)
	}
	drive(e, "ynyy")
	if got := bufText(e); got != "X foo!\nfoo\nbar X\nzzz\nX end" {
		t.Errorf(":so: %q", got)
	}
	if e.sourcing != 0 || e.ifName != "" || statusRow(e) != "" {
		t.Errorf(":so: sourcing %d, ifName %q, status %q", e.sourcing, e.ifName, statusRow(e))
	}
	e, _, _ = newTestEngine(t, confirmFix)
	drive(e, ":so "+path+"\ryq")
	if got := bufText(e); got != "X foo\nfoo\nbar foo\nzzz\nfoo end" || e.scr.msg != "Interrupted" {
		t.Errorf(":so q: %q, msg %q", got, e.scr.msg)
	}

	e, _, _ = newTestEngine(t, confirmFix)
	drive(e, "Go%s/foo/Y/c|1s/$/!/\x1b\"ayydd:@a\rynyy")
	if got := bufText(e); got != "Y foo!\nfoo\nbar Y\nzzz\nY end" {
		t.Errorf(":@: %q", got)
	}
}
