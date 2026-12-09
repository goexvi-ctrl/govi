package engine

import "testing"

// D318: in the terminal :r !cmd gives the command the terminal as its
// standard input (nvi ex_filter.c FILTER_READ) and reads its output into the
// file. The display is not left for the normal screen and there is no
// continue prompt: nvi switches to ex mode without SA_ALTERNATE and sets
// SC_EX_WAIT_NO. The display, set aside by TermRead, is given back by
// TermReturn once the command line is done.
func TestReadTerminal(t *testing.T) {
	e, fe, _ := newTermStubEngine(t, "one\ntwo\n")
	fe.stdin = "hello\n"
	drive(e, ":r !read x; echo got $x\r")
	if len(fe.reads) != 1 || fe.reads[0] != "read x; echo got $x" {
		t.Fatalf("TermRead ran %q", fe.reads)
	}
	if got, want := fe.tr.String(), "<read></read><return>"; got != want {
		t.Fatalf("terminal:\n got %q\nwant %q", got, want)
	}
	if fe.leaves != 0 || fe.returns != 1 || len(fe.ran) != 0 {
		t.Fatalf("leaves %d returns %d ran %q", fe.leaves, fe.returns, fe.ran)
	}
	if got := bufText(e); got != "one\ngot hello\ntwo" {
		t.Fatalf("buffer %q", got)
	}
	if e.scr.cursor.Line != 2 || e.scr.mode != ModeCommand || e.scr.msg != "" {
		t.Fatalf("cursor %v mode %v msg %q", e.scr.cursor, e.scr.mode, e.scr.msg)
	}
	if lines, _, _ := page(e); lines != nil {
		t.Fatalf("output shown in the editor: %q", lines)
	}

	// Its standard error goes into the file too, as nvi's pipe takes both.
	fe.tr.Reset()
	drive(e, ":r !echo err >&2\r")
	if got := bufText(e); got != "one\ngot hello\nerr\ntwo" {
		t.Fatalf("buffer %q", got)
	}
}

// ^C while the command reads the terminal: what it wrote before is read in,
// as nvi's ex_readfp does, and the command fails "Interrupted" without moving
// the cursor (ex_read.c returns before setting it).
func TestReadTerminalInterrupt(t *testing.T) {
	e, fe, _ := newTermStubEngine(t, "one\ntwo\n")
	fe.interrupt, fe.readOut = true, "a\n"
	drive(e, ":r !echo a; read x\r")
	if got := bufText(e); got != "one\na\ntwo" {
		t.Fatalf("buffer %q", got)
	}
	if e.scr.msg != "Interrupted" || e.scr.msgKind != MsgError || e.scr.cursor.Line != 1 {
		t.Fatalf("msg %q kind %v cursor %v", e.scr.msg, e.scr.msgKind, e.scr.cursor)
	}
	drive(e, "u")
	if got := bufText(e); got != "one\ntwo" {
		t.Fatalf("after u: %q", got)
	}
}

// With bangcapture set, or in startup and batch commands, the command keeps
// the empty standard input it had before D318: the terminal is not given.
func TestReadTerminalNotGiven(t *testing.T) {
	e, fe, _ := newTermStubEngine(t, "one\n")
	fe.stdin = "hello\n"
	drive(e, ":set bangcapture\r:r !read x; echo got $x\r")
	if len(fe.reads) != 0 || bufText(e) != "one\ngot" {
		t.Fatalf("bangcapture: reads %q buffer %q", fe.reads, bufText(e))
	}
	drive(e, ":set nobangcapture\r")

	e.EnterEx()
	if _, err := e.ExBatchLine("r !read x; echo batch $x"); err != nil {
		t.Fatal(err)
	}
	if len(fe.reads) != 0 || bufText(e) != "one\ngot\nbatch" {
		t.Fatalf("batch: reads %q buffer %q", fe.reads, bufText(e))
	}
}

// In ex line mode (Q) the terminal is the editor's already: the "!" ex
// writes before the command runs comes first, then the command reads the
// terminal; autoprint shows the last line read.
func TestReadTerminalExMode(t *testing.T) {
	e, fe, _ := newTermStubEngine(t, "one\n")
	fe.stdin = "hello\n"
	e.EnterEx()
	out := e.ExFeedLine("r !read x; echo got $x")
	if got, want := fe.tr.String(), "!\n<read></read>"; got != want {
		t.Fatalf("terminal:\n got %q\nwant %q", got, want)
	}
	// (EnterEx queued the file's status line, which follows.)
	if len(out) == 0 || out[0] != "got hello" {
		t.Fatalf("returned lines %q", out)
	}
	if fe.leaves != 0 || fe.returns != 0 {
		t.Fatalf("leaves %d returns %d", fe.leaves, fe.returns)
	}
}

// Typed after ':' at the continue prompt of a :! run on the terminal, the
// read goes over the ':' line (nvi writes no newline for it), and the
// prompt comes again after it.
func TestReadTerminalAtPrompt(t *testing.T) {
	e, fe, _ := newTermStubEngine(t, "one\n")
	fe.stdin = "hello\n"
	fe.keys = []rune{':', 'q'}
	fe.lines = []termStubLine{{"r !read x; echo got $x", TermLineEnter}}
	drive(e, ":!echo a\r")
	p := promptLastPage
	want := "<leave>\na\n" + p + "\r:r !read x; echo got $x\r<read></read>\r" + p + "<return>"
	if got := fe.tr.String(); got != want {
		t.Fatalf("terminal:\n got %q\nwant %q", got, want)
	}
	if got := bufText(e); got != "one\ngot hello" {
		t.Fatalf("buffer %q", got)
	}
}

// D329: in vi a read filter whose utility exits nonzero fails silently, as
// nvi's does (ex_filter.c passes proc_wait silent for FILTER_READ in SC_VI):
// the output is read in, but the cursor stays where it was, there is no
// message, no bell and no continue prompt, and the display comes straight
// back. The lines read are one change that u takes back.
func TestReadFilterFailVi(t *testing.T) {
	cases := []struct {
		name string
		cmd  string
		text string
	}{
		{"false", ":r !echo a; false\r", "one\ntwo\na\nthree"},
		{"exit3", ":r !echo a; exit 3\r", "one\ntwo\na\nthree"},
		{"no-output", ":r !false\r", "one\ntwo\nthree"},
		// The cursor keeps its line number, though the lines read go
		// above it.
		{"zero", ":0r !echo a; false\r", "a\none\ntwo\nthree"},
		{"last", ":$r !echo a; false\r", "one\ntwo\nthree\na"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, fe, _ := newTermStubEngine(t, "one\ntwo\nthree\n")
			drive(e, "2G2|")
			drive(e, c.cmd)
			if got := bufText(e); got != c.text {
				t.Fatalf("buffer %q, want %q", got, c.text)
			}
			if got, want := fe.tr.String(), "<read></read><return>"; got != want {
				t.Fatalf("terminal:\n got %q\nwant %q", got, want)
			}
			if e.scr.cursor != (Pos{Line: 2, Col: 1}) || e.scr.msg != "" || fe.bells != 0 {
				t.Fatalf("cursor %v msg %q bells %d", e.scr.cursor, e.scr.msg, fe.bells)
			}
			if e.termOut || e.readHeld {
				t.Fatalf("termOut %v readHeld %v", e.termOut, e.readHeld)
			}
			drive(e, "u")
			if got := bufText(e); got != "one\ntwo\nthree" {
				t.Fatalf("after u: %q", got)
			}
		})
	}
}

// D329: the failure is still a failure. The rest of a map is thrown away
// with the bell (nvi ex_cmd err: v_event_flush), a :g stops after the first
// line, with the bell for its pending commands, and the "lines added"
// report is still made.
func TestReadFilterFailViFails(t *testing.T) {
	e, fe, _ := newTermStubEngine(t, "one\ntwo\nthree\n")
	drive(e, ":map Q :r !echo a; false\x16\rx\r")
	drive(e, "2G2|Q")
	if got := bufText(e); got != "one\ntwo\na\nthree" {
		t.Fatalf("map: buffer %q (x ran?)", got)
	}
	if e.scr.cursor != (Pos{Line: 2, Col: 1}) || fe.bells != 1 || e.scr.msg != "" {
		t.Fatalf("map: cursor %v bells %d msg %q", e.scr.cursor, fe.bells, e.scr.msg)
	}

	e, fe, _ = newTermStubEngine(t, "one\ntwo\nthree\n")
	drive(e, "2G2|:g/o/r !echo a; false\r")
	if got := bufText(e); got != "one\na\ntwo\nthree" {
		t.Fatalf(":g: buffer %q", got)
	}
	if e.scr.cursor.Line != 1 || fe.bells != 1 || e.scr.msg != "" {
		t.Fatalf(":g: cursor %v bells %d msg %q", e.scr.cursor, fe.bells, e.scr.msg)
	}

	e, fe, _ = newTermStubEngine(t, "one\ntwo\nthree\n")
	drive(e, ":set report=0\r2G2|:r !echo a; false\r")
	if e.scr.msg != "1 line added" || e.scr.cursor.Line != 2 {
		t.Fatalf("report: msg %q cursor %v", e.scr.msg, e.scr.cursor)
	}
}

// D329: a utility killed by a signal is still reported in vi. nvi writes the
// message on the terminal, the display being set aside for the read
// (vs_msg with SC_SCR_EXWROTE), and waits at the continue prompt before it
// paints the display again. With verbose set, a :g's "pending commands
// discarded" is shown the same way.
func TestReadFilterSignalVi(t *testing.T) {
	e, fe, _ := newTermStubEngine(t, "one\ntwo\n")
	fe.keys = []rune{'\r'}
	drive(e, ":r !echo a; kill -9 $$\r")
	want := "<read></read>echo a; kill -9 $$: received signal: Killed\n" + promptLastPage + "<return>"
	if got := fe.tr.String(); got != want {
		t.Fatalf("terminal:\n got %q\nwant %q", got, want)
	}
	if got := bufText(e); got != "one\na\ntwo" {
		t.Fatalf("buffer %q", got)
	}
	if e.scr.cursor.Line != 1 || e.scr.msg != "" || e.termOut {
		t.Fatalf("cursor %v msg %q termOut %v", e.scr.cursor, e.scr.msg, e.termOut)
	}

	e, fe, _ = newTermStubEngine(t, "one\ntwo\n")
	fe.keys = []rune{'\r'}
	drive(e, ":set verbose\r:g/o/r !echo a; false\r")
	want = "<read></read>" + pendingDiscardedMsg + "\n" + promptLastPage + "<return>"
	if got := fe.tr.String(); got != want {
		t.Fatalf("verbose :g terminal:\n got %q\nwant %q", got, want)
	}
	if got := bufText(e); got != "one\na\ntwo" {
		t.Fatalf("verbose :g buffer %q", got)
	}
}

// D329: a startup source or a :source'd file whose read filter fails
// silently stops there, but prints no empty "name, line: " message.
func TestReadFilterFailQuietSource(t *testing.T) {
	e, _, _ := newTermStubEngine(t, "one\n")
	// A startup command has read the file in (D388): with no file the
	// :r would fail with "Command failed, no file read in yet." (D390).
	e.startupFile = true
	if err := e.runStartupScript("EXINIT", "r !false"); err != nil {
		t.Fatal(err)
	}
	if out := e.TakeStartupOutput(); len(out) != 0 {
		t.Fatalf("startup output %q", out)
	}
	se := &SourceError{File: "f", Line: 1, Err: errQuiet}
	if got := se.Error(); got != "" {
		t.Fatalf("SourceError %q", got)
	}
	se.Err = withDiscard(errQuiet)
	if got, want := se.Error(), "f, 1: "+pendingDiscardedMsg; got != want {
		t.Fatalf("SourceError %q, want %q", got, want)
	}
}

// D329: at the continue prompt of a :! run on the terminal, a read filter
// that fails silently writes no empty message line before the next prompt.
func TestReadFilterFailAtPrompt(t *testing.T) {
	e, fe, _ := newTermStubEngine(t, "one\n")
	fe.keys = []rune{':', 'q'}
	fe.lines = []termStubLine{{"r !echo a; false", TermLineEnter}}
	drive(e, ":!echo a\r")
	p := promptLastPage
	want := "<leave>\na\n" + p + "\r:r !echo a; false\r<read></read>\r" + p + "<return>"
	if got := fe.tr.String(); got != want {
		t.Fatalf("terminal:\n got %q\nwant %q", got, want)
	}
	if got := bufText(e); got != "one\na" || e.scr.cursor.Line != 1 {
		t.Fatalf("buffer %q cursor %v", got, e.scr.cursor)
	}
}
