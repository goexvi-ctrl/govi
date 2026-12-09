package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// D304: nvi writes error messages (M_ERR, and M_BERR, M_SYSERR once shown)
// in inverse video (vi/vs_msg.c vs_msg and vs_output, SA_INVERSE): the text of
// the message and the ';' or '.' that ends it, not the blank that joins the
// next message nor the rest of the row. The inverseerrors option (govi only,
// on by default) turns it off.

func inv(spans ...[2]int) []Span {
	var out []Span
	for _, s := range spans {
		out = append(out, Span{Start: s[0], End: s[1], Style: StyleReverse})
	}
	return out
}

func TestErrorInverseStatusRow(t *testing.T) {
	e := numberedEngine(t, 5)
	v := view{e.scr}

	drive(e, ":zzz\r")
	if e.scr.msg != "The zzz command is unknown." {
		t.Fatalf("msg %q", e.scr.msg)
	}
	if got, want := v.MessageInverse(), inv([2]int{0, 27}); !reflect.DeepEqual(got, want) {
		t.Errorf(":zzz: inverse %v, want %v", got, want)
	}

	drive(e, "/\\(\r")
	if got, want := v.MessageInverse(), inv([2]int{0, len([]rune(e.scr.msg))}); !reflect.DeepEqual(got, want) {
		t.Errorf("%q: inverse %v, want %v", e.scr.msg, got, want)
	}

	// An informational message is not inverse, nor is the colon line.
	drive(e, ":set report=1\r2dd")
	if e.scr.msgKind == MsgError || v.MessageInverse() != nil {
		t.Errorf("%q: inverse %v", e.scr.msg, v.MessageInverse())
	}
	drive(e, ":zzz")
	if got := v.MessageInverse(); got != nil {
		t.Errorf("colon line: inverse %v", got)
	}
	drive(e, "\x1b")

	// Off, an error message is shown like the others.
	drive(e, ":set noinverseerrors\r:zzz\r")
	if e.scr.msgKind != MsgError {
		t.Fatalf("msg %q kind %v", e.scr.msg, e.scr.msgKind)
	}
	if got := v.MessageInverse(); got != nil {
		t.Errorf("noinverseerrors: inverse %v", got)
	}
}

// "Interrupted" at the more-prompt is an error message.
func TestErrorInverseInterrupted(t *testing.T) {
	e := numberedEngine(t, 60)
	drive(e, ":%p\r")
	ctrlKey(e, 'c')
	if got, want := (view{e.scr}).MessageInverse(), inv([2]int{0, 11}); e.scr.msg != "Interrupted" || !reflect.DeepEqual(got, want) {
		t.Errorf("msg %q inverse %v, want %v", e.scr.msg, got, want)
	}
}

// Messages joined with "; " on the status row: each error is inverse with
// the ';' after it (nvi writes the separator with the previous message's
// type) and the final '.' (vs_ex_resolve, the same); the blank is not.
func TestErrorInverseJoined(t *testing.T) {
	e := numberedEngine(t, 5)
	e.Resize(23, 132)
	drive(e, ":set ai=1 nu=1\r")
	want := "set: [no]ai option doesn't take a value; set: [no]nu option doesn't take a value."
	if e.scr.msg != want {
		t.Fatalf("msg %q", e.scr.msg)
	}
	if got, w := (view{e.scr}).MessageInverse(), inv([2]int{0, 40}, [2]int{41, 81}); !reflect.DeepEqual(got, w) {
		t.Errorf("inverse %v, want %v", got, w)
	}

	// The message area itself: an informational message joined to an
	// error, and the other way round.
	for _, c := range []struct {
		first, second MessageKind
		text          string
		want          []Span
	}{
		{MsgInfo, MsgError, "abc; Bad thing.", inv([2]int{5, 15})},
		{MsgError, MsgInfo, "Bad; abc.", inv([2]int{0, 4})},
		{MsgError, MsgError, "Bad; Worse.", inv([2]int{0, 4}, [2]int{5, 11})},
	} {
		a := newMsgArea(5, 80)
		a.message(c.first, map[MessageKind]string{MsgInfo: "abc", MsgError: "Bad"}[c.first])
		a.message(c.second, map[MessageKind]string{MsgInfo: "abc.", MsgError: map[bool]string{true: "Worse.", false: "Bad thing."}[c.first == MsgError]}[c.second])
		a.finish()
		r := a.scr[a.lastLine()]
		if r.text != c.text || !reflect.DeepEqual(r.inv, c.want) {
			t.Errorf("%v+%v: %q inverse %v, want %q %v", c.first, c.second, r.text, r.inv, c.text, c.want)
		}
	}
}

// In the output area each line keeps its own runs: output is not inverse,
// an error message is, and so is each line of one split over several.
func TestErrorInverseOverlay(t *testing.T) {
	e := numberedEngine(t, 5)
	v := view{e.scr}
	drive(e, ":1,2p|zzz\r")
	lines, _, _ := page(e)
	if !reflect.DeepEqual(lines, []string{"001", "002", "The zzz command is unknown."}) {
		t.Fatalf("lines %q", lines)
	}
	if got, want := v.PendingOutputInverse(), [][]Span{nil, nil, inv([2]int{0, 27})}; !reflect.DeepEqual(got, want) {
		t.Errorf("inverse %v, want %v", got, want)
	}
	drive(e, " ")

	drive(e, ":"+strings.Repeat("z", 90)+"\r")
	lines, _, _ = page(e)
	if len(lines) != 3 {
		t.Fatalf("lines %q", lines)
	}
	got := v.PendingOutputInverse()
	for i, l := range lines {
		if want := inv([2]int{0, len([]rune(l))}); i >= len(got) || !reflect.DeepEqual(got[i], want) {
			t.Errorf("line %d %q: inverse %v", i, l, got)
		}
	}
	drive(e, " ")

	drive(e, ":set noinverseerrors\r:1,2p|zzz\r")
	if got := v.PendingOutputInverse(); got != nil {
		t.Errorf("noinverseerrors: inverse %v", got)
	}
}

// In ex mode an error message is marked for the line host to write in
// standout (nvi vs_msg in ex mode); output and informational messages are
// not.
func TestErrorInverseExMode(t *testing.T) {
	e := exModeEngine(t, "a\nb\n", 80)
	check := func(cmd string, want []ExLine) {
		t.Helper()
		if got := e.ExFeed(cmd); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %+v, want %+v", cmd, got, want)
		}
	}
	check("zzz", []ExLine{{"The zzz command is unknown", true}})
	check("1,2p|zzz", []ExLine{{"a", false}, {"b", false}, {"The zzz command is unknown", true}})
	check("set zzz yyy", []ExLine{
		{"set: no zzz option: 'set all' gives all option values", true},
		{"set: no yyy option: 'set all' gives all option values", true},
	})
	check("$", []ExLine{{"b", false}})
	check("", []ExLine{{"Illegal address: only 2 lines in the file", true}})
	check("!false", []ExLine{{"false: exited with status 1", true}, {"!", false}})
	if out := e.ExFeedLine("zzz"); !reflect.DeepEqual(out, []string{"The zzz command is unknown"}) {
		t.Errorf("ExFeedLine: %q", out)
	}
	if !e.InverseErrors() {
		t.Error("InverseErrors is off by default")
	}
	check("set noinverseerrors", nil)
	check("zzz", []ExLine{{"The zzz command is unknown", false}})
	if e.InverseErrors() {
		t.Error("InverseErrors with noinverseerrors")
	}
}

// The ex transcript the GUI draws marks its error lines too.
func TestErrorInverseExTranscript(t *testing.T) {
	e := exModeEngine(t, "a\nb\n", 80)
	drive(e, "zzz\r1p\r")
	v := view{e.scr}
	if got, want := v.ExTranscript(), []string{":zzz", "The zzz command is unknown", ":1p", "a"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("transcript %q", got)
	}
	if got, want := v.ExTranscriptInverse(), []bool{false, true}; !reflect.DeepEqual(got, want) {
		t.Errorf("inverse %v, want %v", got, want)
	}
	drive(e, "set noinverseerrors\r")
	if got := v.ExTranscriptInverse(); got != nil {
		t.Errorf("noinverseerrors: %v", got)
	}
}

// The errors in the startup output (-c, the startup files, a bad -w) are
// marked; the -c command's own output is not.
func TestErrorInverseStartup(t *testing.T) {
	e := numberedEngine(t, 3)
	e.RunStartupCmd("zzz", false)
	e.AddStartupMessage("bad window size")
	want := []ExLine{{"-c option, 1: The zzz command is unknown", true}, {"bad window size", true}}
	if got := e.TakeStartupLines(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	e.RunStartupCmd("2p", false)
	if got := e.TakeStartupLines(); !reflect.DeepEqual(got, []ExLine{{"002", false}}) {
		t.Errorf("2p: %+v", got)
	}
	e.RunStartupCmd("zzz", false)
	if got := e.TakeStartupOutput(); !reflect.DeepEqual(got, []string{"-c option, 1: The zzz command is unknown"}) {
		t.Errorf("TakeStartupOutput: %q", got)
	}
}

// termStubSO is a terminal host with standout (TermStandout).
type termStubSO struct{ termStub }

func (f *termStubSO) TermWriteStandout(s string) { f.tr.WriteString("<so>" + s + "<se>") }

// On the terminal, after a :!, an error message is written in standout, the
// newline inside it, as nvi writes it; output and the prompt are not.
func TestErrorInverseTerminal(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f")
	if err := os.WriteFile(path, []byte("abc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fe := &termStubSO{}
	e := New(fe, Options{})
	cleanupEngine(t, e)
	if err := e.Open(path); err != nil {
		t.Fatal(err)
	}
	e.Resize(9, 60)
	e.exExecute("set shell=/bin/sh")

	fe.keys = []rune{':', ' '}
	fe.lines = []termStubLine{{"zzz", TermLineEnter}}
	drive(e, ":!false\r")
	want := "<leave>\n<so>false: exited with status 1\n<se>" + promptLastPage +
		"\r:zzz\n<so>The zzz command is unknown\n<se>" + promptLastPage + "<return>"
	if got := fe.tr.String(); got != want {
		t.Fatalf("terminal:\n got %q\nwant %q", got, want)
	}

	fe.tr.Reset()
	drive(e, ":set noinverseerrors\r")
	fe.keys = []rune{' '}
	drive(e, ":!false\r")
	if got, want := fe.tr.String(), "<leave>\nfalse: exited with status 1\n"+promptLastPage+"<return>"; got != want {
		t.Fatalf("noinverseerrors:\n got %q\nwant %q", got, want)
	}
}

// :mkexrc writes inverseerrors only when it is off: nvi does not know the
// option, and on is the default.
func TestInverseErrorsMkexrc(t *testing.T) {
	e := numberedEngine(t, 1)
	rc := filepath.Join(t.TempDir(), "x.rc")
	mk := func() string {
		t.Helper()
		if err := e.exExecute("mkexrc! " + rc); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(rc)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if got := mk(); strings.Contains(got, "inverseerrors") {
		t.Errorf("default setup writes inverseerrors:\n%s", got)
	}
	e.exExecute("set noinverseerrors")
	if got := mk(); !strings.Contains(got, "\nset noignorecase\nset noinverseerrors\nset keytime=6") {
		t.Errorf("noinverseerrors: no \"set noinverseerrors\" line in its place:\n%s", got)
	}
}

// TestInfoFailureNotInverse: a command that fails with an nvi M_INFO message
// (an empty tag stack, :unmap of a key that is not mapped; D321) shows it as
// information, not in inverse video, in vi, in ex mode and after -c, and
// with no "-c option, 1: " prefix. The pending-commands report after it is
// still an error.
func TestInfoFailureNotInverse(t *testing.T) {
	for _, k := range []string{":tagpop\r", ":unmap x\r", "\x14"} {
		e := numberedEngine(t, 5)
		v := view{e.scr}
		keys(e, k)
		if e.scr.msg == "" || e.scr.msgKind != MsgInfo || v.MessageInverse() != nil {
			t.Errorf("%q: msg %q kind %v inverse %v, want an info message", k, e.scr.msg, e.scr.msgKind, v.MessageInverse())
		}
	}

	e := numberedEngine(t, 5)
	if k := msgKindOf(e.exExecuteErr(t, "tagpop|1")); k != MsgInfo {
		t.Errorf("tagpop|1: first message kind %v, want MsgInfo", k)
	}

	e = numberedEngine(t, 5)
	e.EnterEx()
	e.TakeMessage()
	if got, want := e.ExFeed("tagpop"), []ExLine{{tagStackEmptyMsg, false}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Q tagpop: got %+v, want %+v", got, want)
	}

	e = numberedEngine(t, 3)
	e.RunStartupCmd("tagpop", false)
	if got, want := e.TakeStartupLines(), []ExLine{{tagStackEmptyMsg, false}}; !reflect.DeepEqual(got, want) {
		t.Errorf("-c tagpop: got %+v, want %+v", got, want)
	}
}

func (e *Engine) exExecuteErr(t *testing.T, line string) error {
	t.Helper()
	err := e.exExecute(line)
	if err == nil {
		t.Fatalf("%s: no error", line)
	}
	return err
}
