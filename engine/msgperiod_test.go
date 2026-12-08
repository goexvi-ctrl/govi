package engine

import (
	"slices"
	"strings"
	"testing"
)

// D192: the trailing period of a message follows nvi's message path, not
// the message text. nvi's vs_msg drops a period a message ends with (so
// that messages can be joined with "; "); vs_ex_resolve writes one after
// the last message of a colon command, and vs_msg writes one when a message
// line is followed by a message that needs a new line. A vi command's
// message, output (M_NONE), and what is written in ex mode, a batch script,
// before the screen starts (-c, startup files) or on the ex screen (:!) are
// shown as they are.

func TestMsgPeriodHelpers(t *testing.T) {
	for _, c := range []struct{ in, drop, colon string }{
		{"No match found", "No match found", "No match found."},
		{"Entering ex input mode.", "Entering ex input mode", "Entering ex input mode."},
		{".", ".", ".."},
		{"", "", "."},
	} {
		if got := msgDropPeriod(c.in); got != c.drop {
			t.Errorf("msgDropPeriod(%q) = %q, want %q", c.in, got, c.drop)
		}
		if got := colonMsgText(c.in); got != c.colon {
			t.Errorf("colonMsgText(%q) = %q, want %q", c.in, got, c.colon)
		}
	}
}

// vs_msg joins messages without their periods; the line is finished with
// one (vs_ex_resolve), and a message that does not fit starts a new line
// after a period.
func TestMsgAreaPeriods(t *testing.T) {
	a := newMsgArea(5, 40)
	a.message(MsgInfo, "one.")
	a.message(MsgError, "two")
	a.finish()
	if got := a.scr[a.lastLine()].text; got != "one; two." {
		t.Fatalf("joined: %q, want %q", got, "one; two.")
	}

	a = newMsgArea(5, 40)
	a.message(MsgInfo, "a message of twenty-five")
	a.message(MsgInfo, "another one of twenty-five.")
	a.finish()
	lines, _, _ := a.block()
	got := append(lines, a.scr[a.lastLine()].text)
	want := []string{"a message of twenty-five.", "another one of twenty-five."}
	if !slices.Equal(got, want) {
		t.Fatalf("two lines: %q, want %q", got, want)
	}

	// Output is written as it is; finish adds nothing after a whole line.
	a = newMsgArea(5, 40)
	a.output(MsgNone, "tabstop=8\n")
	a.finish()
	if got := a.scr[a.lastLine()].text; got != "tabstop=8" {
		t.Fatalf("output: %q", got)
	}
}

// The vi colon command: its last message gets the period; a vi command's
// message does not.
func TestColonMessagePeriod(t *testing.T) {
	for _, c := range []struct{ keys, msg string }{
		{":zzz\r", "The zzz command is unknown."},
		{":n\r", "No more files to edit."},
		{":e #\r", "No filename to substitute for #."},
		{":3,1d\r", "The second address is smaller than the first."},
		{":s/\\(/x/\r", "RE error: parentheses not balanced."},
		{":/zzz/d\r", "Pattern not found."},
		{":set nows\r:/zzz/d\r", "Reached end-of-file without finding the pattern."},
		{":'ad\r", "Mark a: not set."},
		// Kept wording (D194): the period of nvi's equivalent message.
		{"x:q\r", "No write since last change (use ! to override)."},
		// A map running a colon command is a colon command.
		{":map Q :zzz\x16\r\rQ", "The zzz command is unknown."},
		// vi commands.
		{"/\\(\r", "RE error: parentheses not balanced"},
		{"/zzz\r", "Pattern not found"},
		{"\"ap", "Buffer a is empty"},
		{"GJ", "No following lines to join"},
		{"\x14", "The tags stack is empty"},
	} {
		e, _, _ := newTestEngine(t, "one\ntwo\n")
		e.Resize(24, 80)
		drive(e, c.keys)
		if got := msgOf(e); !strings.HasSuffix(got, c.msg) || (strings.HasSuffix(c.msg, ".") != strings.HasSuffix(got, ".")) {
			t.Errorf("%q: message %q, want %q", c.keys, got, c.msg)
		}
	}
}

// :f shows the status line from the command (ex_file calls msgq_status),
// so it gets the period, where the status of a file just entered does not.
func TestFileCommandPeriod(t *testing.T) {
	e, _, path := newTestEngine(t, "one\ntwo\n")
	e.Resize(24, 300)
	drive(e, ":f\r")
	if want := path + ": unmodified: line 1 of 2 [50%]."; msgOf(e) != want {
		t.Fatalf(":f: %q, want %q", msgOf(e), want)
	}
}

// Ex output from a colon command (nvi ex_printf, M_NONE) has no period.
func TestColonOutputNoPeriod(t *testing.T) {
	for _, c := range []struct{ keys, msg string }{
		{":=\r", "2"},
		{":set ts?\r", "tabstop=8"},
		{":args\r", ""},
		{":2p\r", "two"},
		{":ve\r", ""},
	} {
		e, _, path := newTestEngine(t, "one\ntwo\n")
		e.scr.argv, e.scr.argIdx = []string{"f.txt"}, 0
		e.Resize(24, 80)
		drive(e, c.keys)
		want := c.msg
		switch c.keys {
		case ":args\r":
			want = "[f.txt]"
		case ":ve\r":
			want = VersionString() + "."
		}
		if got := msgOf(e); got != want {
			t.Errorf("%q: message %q, want %q (file %s)", c.keys, got, want, path)
		}
	}
}

// Messages of the commands of a '|' line are all shown (nvi msgq), joined
// on the status row with the period at the end.
func TestBarCommandsKeepMessages(t *testing.T) {
	e, _, path := newTestEngine(t, "one\ntwo\n")
	e.Resize(24, 300)
	drive(e, ":w|zzz\r")
	want := path + ": 2 lines, 8 characters; The zzz command is unknown."
	if got := msgOf(e); got != want {
		t.Fatalf(":w|zzz: %q, want %q", got, want)
	}
	drive(e, ":w|w\r")
	want = path + ": 2 lines, 8 characters; " + path + ": 2 lines, 8 characters."
	if got := msgOf(e); got != want {
		t.Fatalf(":w|w: %q, want %q", got, want)
	}
	// In ex mode each is printed, as it is.
	e.enterExMode()
	out := e.ExFeedLine("w|zzz")
	want2 := []string{path + ": 2 lines, 8 characters", "The zzz command is unknown"}
	if !slices.Equal(out, want2) {
		t.Fatalf("ex w|zzz: %q, want %q", out, want2)
	}
}

// The report and "Interrupted" are made by the vi loop after the colon
// command is resolved: no period, and below a line the command left.
func TestReportAfterColonMessage(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\nb\nc\nd\n")
	e.Resize(24, 80)
	drive(e, ":set report=1\r:1,2d\r")
	if got := msgOf(e); got != "2 lines deleted" {
		t.Fatalf(":1,2d: %q", got)
	}
	drive(e, ":1,2d|zzz\r")
	lines, _, prompt := page(e)
	want := []string{"The zzz command is unknown.", "2 lines deleted"}
	if !slices.Equal(lines, want) || prompt != promptContinue {
		t.Fatalf(":1,2d|zzz: lines %q prompt %q", lines, prompt)
	}
}

// :! runs on the ex screen in nvi: its messages are written as they are
// (D302's kept message, no period); a write filter's are vi messages.
func TestBangMessagesNoPeriod(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\n")
	e.Resize(24, 80)
	e.SetCommandRunner(&fakeRunner{status: 1})
	drive(e, ":!false\r")
	lines, _, _ := page(e)
	if len(lines) != 1 || lines[0] != "false: exited with status 1" {
		t.Fatalf(":!false: lines %q", lines)
	}
	drive(e, " :w !false\r")
	lines, _, _ = page(e)
	if len(lines) != 1 || lines[0] != "false: exited with status 1." {
		t.Fatalf(":w !false: lines %q", lines)
	}
}

// Ex mode, batch scripts and -c show the text as it is.
func TestExPathsNoPeriod(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\n")
	e.enterExMode()
	if out := e.ExFeedLine("zzz"); !slices.Equal(out, []string{"The zzz command is unknown"}) {
		t.Errorf("Q zzz: %q", out)
	}
	if out := e.ExFeedLine("s/\\(/x/"); !slices.Equal(out, []string{"RE error: parentheses not balanced"}) {
		t.Errorf("Q s: %q", out)
	}

	e, _, _ = newTestEngine(t, "one\ntwo\n")
	e.EnterEx()
	if _, msg := exBatch(e, "n"); msg != "No more files to edit" {
		t.Errorf("batch n: %q", msg)
	}

	e, _, _ = newTestEngine(t, "one\ntwo\n")
	e.RunStartupCmd("zzz", false)
	if out := e.TakeStartupOutput(); !slices.Equal(out, []string{"-c option, 1: The zzz command is unknown"}) {
		t.Errorf("-c zzz: %q", out)
	}
}
