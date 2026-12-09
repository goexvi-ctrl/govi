package engine

import "testing"

// D318: in the terminal :r !cmd gives the command the terminal as its
// standard input (nvi ex_filter.c FILTER_READ) and reads its output into the
// file. The display is not left for the normal screen and there is no
// continue prompt: nvi switches to ex mode without SA_ALTERNATE and sets
// SC_EX_WAIT_NO.
func TestReadTerminal(t *testing.T) {
	e, fe, _ := newTermStubEngine(t, "one\ntwo\n")
	fe.stdin = "hello\n"
	drive(e, ":r !read x; echo got $x\r")
	if len(fe.reads) != 1 || fe.reads[0] != "read x; echo got $x" {
		t.Fatalf("TermRead ran %q", fe.reads)
	}
	if got, want := fe.tr.String(), "<read></read>"; got != want {
		t.Fatalf("terminal:\n got %q\nwant %q", got, want)
	}
	if fe.leaves != 0 || fe.returns != 0 || len(fe.ran) != 0 {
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
