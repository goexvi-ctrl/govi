package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// termStub is a host that can give the terminal to a :! command
// (TerminalRunner). The "terminal" is a transcript: what the engine writes,
// the commands' output, and markers for the calls that change the screen.
type termStub struct {
	captureFrontend
	tr        strings.Builder
	stdin     string // the command's standard input
	interrupt bool   // TermRun reports a ^C
	keys      []rune // answers to TermKey, in order
	lines     []termStubLine
	leaves    int
	returns   int
	ran       []string
	reads     []string // the read filters run with TermRead
	readOut   string   // what an interrupted TermRead's command wrote first
	intrErr   error    // how the interrupted command ended

	interruptFrom int // TermRun is interrupted from this command on
}

type termStubLine struct {
	text string
	end  TermLineEnd
}

func (f *termStub) TermLeave() error   { f.leaves++; f.tr.WriteString("<leave>"); return nil }
func (f *termStub) TermWrite(s string) { f.tr.WriteString(s) }
func (f *termStub) StartupWrite(lines []ExLine) {
	f.tr.WriteString("<startup>")
	for _, l := range lines {
		f.tr.WriteString(l.Text + "\n")
	}
}
func (f *termStub) TermReturn() { f.returns++; f.tr.WriteString("<return>") }

func (f *termStub) TermRun(c *exec.Cmd) (bool, error) {
	f.ran = append(f.ran, c.Args[len(c.Args)-1])
	if f.interrupt && len(f.ran) > f.interruptFrom {
		return true, f.intrErr
	}
	c.Stdin = strings.NewReader(f.stdin)
	c.Stdout, c.Stderr = &f.tr, &f.tr
	return false, c.Run()
}

// TermRead runs a read filter with stdin as the terminal's input; its output
// goes where the engine sent it. The transcript gets <read> and </read>.
func (f *termStub) TermRead(c *exec.Cmd) (bool, error) {
	f.reads = append(f.reads, c.Args[len(c.Args)-1])
	f.tr.WriteString("<read>")
	defer f.tr.WriteString("</read>")
	if f.interrupt {
		c.Stdout.Write([]byte(f.readOut))
		return true, nil
	}
	c.Stdin = strings.NewReader(f.stdin)
	return false, c.Run()
}

func (f *termStub) TermKey(prompt string, queued func() (rune, bool)) (rune, error) {
	f.tr.WriteString(prompt)
	if r, ok := queued(); ok {
		f.tr.WriteString("<queued>")
		return r, nil
	}
	if len(f.keys) == 0 {
		f.tr.WriteString("<no key>")
		return 'z', nil
	}
	k := f.keys[0]
	f.keys = f.keys[1:]
	return k, nil
}

func (f *termStub) TermLine(func() (rune, bool)) (string, TermLineEnd, error) {
	l := f.lines[0]
	f.lines = f.lines[1:]
	f.tr.WriteString("\r:" + l.text)
	return l.text, l.end, nil
}

func newTermStubEngine(t *testing.T, content string) (*Engine, *termStub, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "f")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	fe := &termStub{}
	e := New(fe, Options{})
	cleanupEngine(t, e)
	if err := e.Open(path); err != nil {
		t.Fatal(err)
	}
	e.Resize(9, 60)
	e.exExecute("set shell=/bin/sh")
	return e, fe, path
}

// D307: in the terminal :!cmd leaves the display, runs on the terminal with
// the terminal as its input (read gets what is typed), and waits at the
// continue prompt there; the warn message comes after nvi's newline, before
// the command. The key that ends the wait is not run as a command.
func TestBangTerminal(t *testing.T) {
	e, fe, _ := newTermStubEngine(t, "abc\n")
	fe.stdin = "hello\n"
	fe.keys = []rune{'x'}
	drive(e, "x:!read x; echo got $x\r")
	want := "<leave>\nFile modified since last write.\ngot hello\n" + promptLastPage + "<return>"
	if got := fe.tr.String(); got != want {
		t.Fatalf("terminal:\n got %q\nwant %q", got, want)
	}
	if fe.leaves != 1 || fe.returns != 1 {
		t.Fatalf("leaves %d returns %d, want 1 and 1", fe.leaves, fe.returns)
	}
	if lines, _, _ := page(e); lines != nil {
		t.Fatalf("the output was also shown in the editor: %q", lines)
	}
	if e.scr.msg != "" || e.scr.mode != ModeCommand {
		t.Fatalf("after the return: msg %q mode %v", e.scr.msg, e.scr.mode)
	}
	if got := string(e.scr.lineRunes(1)); got != "bc" {
		t.Fatalf("line = %q: the key that ended the wait ran as a command", got)
	}
	if e.termOut {
		t.Fatal("termOut still set")
	}

	// :!true waits too, with nothing but the newline before the prompt.
	fe.tr.Reset()
	fe.keys = []rune{' '}
	drive(e, ":set nowarn\r:!true\r")
	if got, want := fe.tr.String(), "<leave>\n"+promptLastPage+"<return>"; got != want {
		t.Fatalf(":!true:\n got %q\nwant %q", got, want)
	}
}

// D302 (KEEP) on the terminal path: the exit status is written on the
// terminal, before the prompt, where nvi's proc_wait writes it; the echo of
// an expanded command (D205, KEEP) stays on the status row.
func TestBangTerminalMessages(t *testing.T) {
	e, fe, path := newTermStubEngine(t, "abc\n")
	fe.keys = []rune{' '}
	drive(e, ":!false\r")
	want := "<leave>\nfalse: exited with status 1\n" + promptLastPage + "<return>"
	if got := fe.tr.String(); got != want {
		t.Fatalf(":!false:\n got %q\nwant %q", got, want)
	}
	if e.scr.msg != "" {
		t.Fatalf(":!false left %q on the status row", e.scr.msg)
	}

	fe.tr.Reset()
	fe.keys = []rune{' '}
	drive(e, ":!echo %\r")
	if got, want := fe.tr.String(), "<leave>\n"+path+"\n"+promptLastPage+"<return>"; got != want {
		t.Fatalf(":!echo %%:\n got %q\nwant %q", got, want)
	}
	if want := "!echo " + path; e.scr.msg != want {
		t.Fatalf("status row %q, want the bang echo %q", e.scr.msg, want)
	}
}

// ':' at the terminal continue prompt reads another ex command; its output
// and messages go on below it, and the prompt comes again -- over the ':'
// line when nothing came after it, and then the next output is a line lower,
// as nvi's is. A :! there does not leave the display
// again or write nvi's leading newline. An empty line prompts again;
// erasing past the ':' goes back.
func TestBangTerminalContinue(t *testing.T) {
	e, fe, _ := newTermStubEngine(t, "abc\n")
	fe.keys = []rune{':', ':', ':', ':', ':', 'q'}
	fe.lines = []termStubLine{
		{"!echo two", TermLineEnter},
		{"set ts=4", TermLineEnter},
		{"set ts?", TermLineEnter},
		{"", TermLineEmpty},
		{"e! #", TermLineEnter},
	}
	drive(e, ":!echo one\r")
	p := promptLastPage
	want := "<leave>\none\n" + p +
		"\r:!echo two\ntwo\n" + p +
		"\r:set ts=4\r" + p +
		"\r:set ts?\n\ntabstop=4\n" + p +
		"\r:" + p +
		"\r:e! #\n\nNo filename to substitute for #\n" + p + "<return>"
	if got := fe.tr.String(); got != want {
		t.Fatalf("terminal:\n got %q\nwant %q", got, want)
	}
	if fe.leaves != 1 || fe.returns != 1 || len(fe.ran) != 2 {
		t.Fatalf("leaves %d returns %d ran %q", fe.leaves, fe.returns, fe.ran)
	}
	if e.scr.msg != "" {
		t.Fatalf("status row %q after the return", e.scr.msg)
	}

	fe.tr.Reset()
	fe.keys = []rune{':'}
	fe.lines = []termStubLine{{"", TermLineCancel}}
	drive(e, ":!true\r")
	if got, want := fe.tr.String(), "<leave>\n"+p+"\r:<return>"; got != want {
		t.Fatalf("cancel:\n got %q\nwant %q", got, want)
	}
}

// ^C: a command interrupted on the terminal goes back without the prompt,
// as does ^C at the prompt or on the ':' line; each says "Interrupted".
func TestBangTerminalInterrupt(t *testing.T) {
	e, fe, _ := newTermStubEngine(t, "abc\n")
	fe.interrupt = true
	drive(e, ":!sleep 5\r")
	if got, want := fe.tr.String(), "<leave>\n<return>"; got != want {
		t.Fatalf("interrupted command:\n got %q\nwant %q", got, want)
	}
	if e.scr.msg != "Interrupted" || e.scr.msgKind != MsgError {
		t.Fatalf("msg %q kind %v", e.scr.msg, e.scr.msgKind)
	}

	fe.interrupt = false
	fe.tr.Reset()
	fe.keys = []rune{0x03}
	drive(e, ":!true\r")
	if got, want := fe.tr.String(), "<leave>\n"+promptLastPage+"<return>"; got != want || e.scr.msg != "Interrupted" {
		t.Fatalf("^C at the prompt: %q msg %q", got, e.scr.msg)
	}

	fe.tr.Reset()
	fe.keys = []rune{':'}
	fe.lines = []termStubLine{{"abc", TermLineInterrupt}}
	drive(e, ":!true\r")
	if e.scr.msg != "Interrupted" || fe.returns != 3 {
		t.Fatalf("^C on the ':' line: msg %q returns %d", e.scr.msg, fe.returns)
	}
	if got := string(e.scr.lineRunes(1)); got != "abc" {
		t.Fatalf("line = %q", got)
	}
}

// How a command that a ^C ended finished is written on the normal screen
// (nvi proc_wait), when it did not end with status 0 (D307).
func TestBangTerminalInterruptMessage(t *testing.T) {
	kill := exec.Command("/bin/sh", "-c", "kill -INT $$").Run()
	exit4 := exec.Command("/bin/sh", "-c", "exit 4").Run()
	for _, c := range []struct {
		err  error
		want string
	}{
		{nil, ""},
		{kill, "sleep 5: received signal: Interrupt\n"},
		{exit4, "sleep 5: exited with status 4\n"},
	} {
		e, fe, _ := newTermStubEngine(t, "abc\n")
		fe.interrupt, fe.intrErr = true, c.err
		drive(e, ":!sleep 5\r")
		if got, want := fe.tr.String(), "<leave>\n"+c.want+"<return>"; got != want {
			t.Errorf("%v:\n got %q\nwant %q", c.err, got, want)
		}
		if e.scr.msg != "Interrupted" || e.scr.msgKind != MsgError {
			t.Errorf("%v: msg %q kind %v", c.err, e.scr.msg, e.scr.msgKind)
		}
	}

	// Typed at the continue prompt, the command is reported the same way.
	e, fe, _ := newTermStubEngine(t, "abc\n")
	fe.interrupt, fe.intrErr = true, kill
	fe.keys = []rune{':'}
	fe.lines = []termStubLine{{"!sleep 5", TermLineEnter}}
	fe.interruptFrom = 1
	drive(e, ":!true\r")
	want := "<leave>\n" + promptLastPage + "\r:!sleep 5\nsleep 5: received signal: Interrupt\n<return>"
	if got := fe.tr.String(); got != want {
		t.Errorf("at the prompt:\n got %q\nwant %q", got, want)
	}
	if e.scr.msg != "Interrupted" {
		t.Errorf("at the prompt: msg %q, want no period", e.scr.msg)
	}
}

// :g with a :! body runs every command on the terminal, then waits once.
func TestBangTerminalGlobal(t *testing.T) {
	e, fe, _ := newTermStubEngine(t, "a\nb\nc\n")
	fe.keys = []rune{' '}
	drive(e, ":g/^/!echo hi\r")
	want := "<leave>\nhi\nhi\nhi\n" + promptLastPage + "<return>"
	if got := fe.tr.String(); got != want {
		t.Fatalf("terminal:\n got %q\nwant %q", got, want)
	}
}

// In ex line mode the terminal is already the editor's: no leaving and no
// prompt; what the command line queued before the command (the echo of an
// expanded command, the warn message) is written first, the closing "!"
// comes after.
func TestBangTerminalExMode(t *testing.T) {
	e, fe, path := newTermStubEngine(t, "abc\n")
	drive(e, "x")
	e.EnterEx()
	out := e.ExFeedLine("!echo %")
	want := "!echo " + path + "\nFile modified since last write.\n" + path + "\n"
	if got := fe.tr.String(); got != want {
		t.Fatalf("terminal:\n got %q\nwant %q", got, want)
	}
	if len(out) != 1 || out[0] != "!" {
		t.Fatalf("returned lines %q, want the closing !", out)
	}
	if fe.leaves != 0 || fe.returns != 0 {
		t.Fatalf("leaves %d returns %d", fe.leaves, fe.returns)
	}
	fe.tr.Reset()
	out = e.ExFeedLine("!false")
	if got := fe.tr.String(); got != "File modified since last write.\n" {
		t.Fatalf("terminal %q", got)
	}
	if strings.Join(out, "|") != "false: exited with status 1|!" {
		t.Fatalf("returned lines %q", out)
	}
}

// bangcapture: a govi-only boolean, off by default in the terminal, where
// setting it brings back the capture of the output into the editor's
// output area; a govi option is not found by a prefix.
func TestBangCaptureOption(t *testing.T) {
	e, fe, _ := newTermStubEngine(t, "abc\n")
	drive(e, ":set bangcapture?\r")
	if e.scr.msg != "nobangcapture" {
		t.Fatalf(":set bangcapture? = %q", e.scr.msg)
	}
	drive(e, ":set bangc\r")
	if !strings.Contains(e.scr.msg, "no bangc option") {
		t.Fatalf(":set bangc = %q, want no such option", e.scr.msg)
	}
	drive(e, ":set bangcapture\r:set\r")
	if lines, _, _ := page(e); !strings.Contains(strings.Join(lines, "\n")+e.scr.msg, "bangcapture") {
		t.Fatalf(":set = %q %q, want bangcapture listed as changed", lines, e.scr.msg)
	}
	drive(e, " :!echo hi\r")
	if lines, _, prompt := page(e); len(lines) != 1 || lines[0] != "hi" || prompt != promptLastPage {
		t.Fatalf("captured output %q prompt %q", lines, prompt)
	}
	if fe.leaves != 0 || len(fe.ran) != 0 {
		t.Fatalf("the terminal was used: leaves %d ran %q", fe.leaves, fe.ran)
	}
	drive(e, " :set nobangcapture\r:set bangcapture?\r")
	if e.scr.msg != "nobangcapture" {
		t.Fatalf("after nobangcapture: %q", e.scr.msg)
	}
}

// A host with no terminal to give (GoVi.app) has bangcapture always on:
// it shows as set, is not listed as changed, and cannot be turned off
// (nvi's OPT_NOUNSET wording). Ex batch mode's host (a BangRunner) is not
// such a host.
func TestBangCaptureForcedWithoutTerminal(t *testing.T) {
	e, _, _ := newTestEngine(t, "abc\n")
	drive(e, ":set bangcapture?\r")
	if e.scr.msg != "bangcapture" {
		t.Fatalf(":set bangcapture? = %q", e.scr.msg)
	}
	drive(e, ":set nobangcapture\r")
	if e.scr.msg != "set: the bangcapture option may not be turned off" || e.scr.msgKind != MsgError {
		t.Fatalf(":set nobangcapture = %q (%v)", e.scr.msg, e.scr.msgKind)
	}
	if !e.scr.opts.Bool("bangcapture") {
		t.Fatal("bangcapture was turned off")
	}
	drive(e, ":set\r")
	if strings.Contains(e.scr.msg, "bangcapture") {
		t.Fatalf(":set = %q lists bangcapture", e.scr.msg)
	}

	b := New(&bangStubFrontend{}, Options{})
	cleanupEngine(t, b)
	if b.scr.opts.Bool("bangcapture") || b.bangCaptureForced() {
		t.Fatal("a BangRunner host has bangcapture forced on")
	}
	if err := b.exExecute("set bangcapture"); err != nil {
		t.Fatal(err)
	}
	if err := b.exExecute("set nobangcapture"); err != nil {
		t.Fatal(err)
	}
}

// :mkexrc writes bangcapture only when it is on in a terminal: nvi does not
// know the option, so the default is left out, and so is the GUI's forced
// value, which is no setting of the user's.
func TestBangCaptureMkexrc(t *testing.T) {
	dir := t.TempDir()
	mk := func(e *Engine) string {
		t.Helper()
		rc := filepath.Join(dir, "x.rc")
		if err := e.exExecute("mkexrc! " + rc); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(rc)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	e, _, _ := newTermStubEngine(t, "abc\n")
	if got := mk(e); strings.Contains(got, "bangcapture") {
		t.Errorf("default terminal setup writes bangcapture:\n%s", got)
	}
	e.exExecute("set bangcapture")
	if got := mk(e); !strings.Contains(got, "\nset noautowrite\nset bangcapture\nset nobeautify\n") {
		t.Errorf("bangcapture on: no \"set bangcapture\" line in its place:\n%s", got)
	}
	g, _, _ := newTestEngine(t, "abc\n")
	if got := mk(g); strings.Contains(got, "bangcapture") {
		t.Errorf("a host with no terminal writes bangcapture:\n%s", got)
	}
}

// The continue prompt takes the next key the editor has queued, as nvi's
// vs_wait takes the next of its input queue: a map that runs a :! and then
// a <CR> to go on does not wait for a typed key, and the <CR> is not run as
// a command after the return.
func TestBangTerminalQueuedKey(t *testing.T) {
	e, fe, _ := newTermStubEngine(t, "a\nb\nc\n")
	drive(e, ":map g :!echo hi\x16\r\x16\r\r")
	drive(e, "g")
	want := "<leave>\nhi\n" + promptLastPage + "<queued><return>"
	if got := fe.tr.String(); got != want {
		t.Fatalf("terminal:\n got %q\nwant %q", got, want)
	}
	if e.scr.cursor.Line != 1 {
		t.Fatalf("cursor on line %d: the mapped <CR> ran as a command", e.scr.cursor.Line)
	}
	if e.queuedKeys != 0 {
		t.Fatalf("queuedKeys = %d", e.queuedKeys)
	}
}

// The continue prompt at the terminal is cut to the screen's width, so that
// it stays on one row of a narrow screen (nvi vs_wait).
func TestBangTerminalPromptWidth(t *testing.T) {
	e, fe, _ := newTermStubEngine(t, "abc\n")
	fe.keys = []rune{'q'}
	drive(e, ":set columns=30\r:!echo one\r")
	if got, want := fe.tr.String(), "<leave>\none\n"+promptLastPage[:30]+"<return>"; got != want {
		t.Errorf("terminal %q, want %q", got, want)
	}
}
