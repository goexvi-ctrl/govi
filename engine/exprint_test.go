package engine

import (
	"slices"
	"strings"
	"testing"
)

// exOut runs ex command lines in ex (Q) mode and returns the last one's
// output.
func exOut(t *testing.T, e *Engine, cmds ...string) []string {
	t.Helper()
	var out []string
	for _, c := range cmds {
		out = e.ExFeedLine(c)
	}
	return out
}

// exModeEngine is an engine on content in ex mode, on a cols-wide screen.
func exModeEngine(t *testing.T, content string, cols int) *Engine {
	t.Helper()
	e, _, _ := newTestEngine(t, content)
	e.Resize(23, cols)
	e.EnterEx()
	e.TakeMessage()
	return e
}

// D072: ex prints control characters by name and expands tabs to the
// tabstop (nvi ex_prchars); with list a tab is ^I and the line ends in $
// (govi keeps the $ with the list option too).
func TestExPrintTabsAndControls(t *testing.T) {
	e := exModeEngine(t, "x\x01y\x1bz\x7f\na\tb\t\tc\n", 80)
	cases := []struct {
		cmds []string
		want []string
	}{
		{[]string{"1p"}, []string{"x^Ay^[z^?"}},
		{[]string{"2p"}, []string{"a       b               c"}},
		{[]string{"set ts=3", "2p"}, []string{"a  b     c"}},
		{[]string{"set list", "2p"}, []string{"a^Ib^I^Ic$"}},
		{[]string{"set nolist", "2l"}, []string{"a^Ib^I^Ic$"}},
	}
	for _, c := range cases {
		if got := exOut(t, e, c.cmds...); !slices.Equal(got, c.want) {
			t.Errorf("%q: got %q, want %q", c.cmds, got, c.want)
		}
	}

	// In vi mode the line is shown on the status row the same way.
	e2, _, _ := newTestEngine(t, "a\tb\t\tc\n")
	drive(e2, ":set ts=3\r:p\r")
	if e2.scr.msg != "a  b     c" {
		t.Errorf("vi :p msg = %q, want %q", e2.scr.msg, "a  b     c")
	}
}

// D072: a line wider than the screen is broken at the screen width; a tab
// goes no further than the last column, and a name that does not fit is
// split over the lines (nvi ex_prchars).
func TestExPrintWrapsAtScreenWidth(t *testing.T) {
	long := strings.Repeat("x", 25)
	e := exModeEngine(t, long+"\n"+strings.Repeat("\t", 4)+"y\n"+strings.Repeat("a", 19)+"\x01b\n", 20)
	want := []string{
		strings.Repeat("x", 20), "xxxxx",
		strings.Repeat(" ", 20), "y",
		strings.Repeat("a", 19) + "^", "Ab",
	}
	if got := exOut(t, e, "1,3p"); !slices.Equal(got, want) {
		t.Errorf("1,3p = %q, want %q", got, want)
	}
}

// D146: the number option numbers the lines of the print commands -- :p,
// :l, a bare address, :g's default print -- as nvi does (ex.c sets
// E_C_HASH), but not an autoprint.
func TestExPrintNumberOption(t *testing.T) {
	e := exModeEngine(t, "line 1\nline 2\nl\tx\nline 4\n", 80)
	cases := []struct {
		cmds []string
		want []string
	}{
		{[]string{"set nu", "2p"}, []string{"     2  line 2"}},
		{[]string{"3l"}, []string{"     3  l^Ix$"}},
		{[]string{"3p"}, []string{"     3  l       x"}},
		{[]string{"2"}, []string{"     2  line 2"}},
		{[]string{"g/line [24]/"}, []string{"     2  line 2", "     4  line 4"}},
		{[]string{"2d"}, []string{"l       x"}},
		{[]string{"set nonu", "1p"}, []string{"line 1"}},
	}
	for _, c := range cases {
		if got := exOut(t, e, c.cmds...); !slices.Equal(got, c.want) {
			t.Errorf("%q: got %q, want %q", c.cmds, got, c.want)
		}
	}

	// From vi the numbered lines are the output page.
	v := numberedEngine(t, 5)
	drive(v, ":set nu\r:2,3p\r")
	if lines, _, _ := page(v); !slices.Equal(lines, []string{"     2  002", "     3  003"}) {
		t.Errorf("vi :2,3p with number: %q", lines)
	}
}

// D288: ^D at the start of the ex ":" line scrolls: it prints the scroll
// option's number of lines after the current one, and is an error at the
// end of the file (nvi C_SCROLL).
func TestExScrollCommand(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 8; i++ {
		b.WriteString("line ")
		b.WriteByte(byte('0' + i))
		b.WriteByte('\n')
	}
	e := exModeEngine(t, b.String(), 80)
	exOut(t, e, "1", "set scroll=5")
	got, err := e.ExScroll()
	if err != nil || !slices.Equal(got, []string{"line 2", "line 3", "line 4", "line 5", "line 6"}) {
		t.Fatalf("first ^D = %q, %v", got, err)
	}
	got, err = e.ExScroll()
	if err != nil || !slices.Equal(got, []string{"line 7", "line 8"}) {
		t.Fatalf("second ^D = %q, %v", got, err)
	}
	if _, err = e.ExScroll(); err == nil || err.Error() != "Illegal address: only 8 lines in the file" {
		t.Fatalf("^D at the end: err = %v", err)
	}
	if e.scr.cursor.Line != 8 {
		t.Fatalf("cursor line = %d, want 8", e.scr.cursor.Line)
	}
}

// D564: with scroll=0 ^D prints nothing and the current line stays. On the
// last line it is an error, as with any other value.
func TestExScrollZero(t *testing.T) {
	e := exModeEngine(t, "a\nb\nc\n", 80)
	exOut(t, e, "set scroll=0")
	for ln := int64(1); ln <= 3; ln++ {
		e.scr.cursor.Line = ln
		want := ""
		if ln == 3 {
			want = "Illegal address: only 3 lines in the file"
		}
		got, err := e.ExScroll()
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		if len(got) != 0 || msg != want {
			t.Errorf("^D on line %d = %q, %v", ln, got, err)
		}
		if e.scr.cursor.Line != ln {
			t.Errorf("^D on line %d moved to line %d", ln, e.scr.cursor.Line)
		}
	}
}

// D141: :set all lists the options nvi lists first, laid out as nvi lays
// them out, and govi's own options after them as a listing of their own;
// :set with no arguments is unchanged.
func TestSetAllGoviOptionsLast(t *testing.T) {
	t.Setenv("CDPATH", "")
	t.Setenv("TERM", "vt100") // a long term= leaves the columns and moves the rest
	e, _, _ := newTestEngine(t, "x\n")
	e.Resize(23, 80)
	out := e.optsDump(optsAll, nil)
	idx := func(s string) int {
		for i, l := range out {
			if strings.Contains(l, s) {
				return i
			}
		}
		t.Fatalf("set all has no %q:\n%s", s, strings.Join(out, "\n"))
		return -1
	}
	// shellmeta is nvi's last long value; govi's options come after it.
	last := idx("shellmeta=")
	for _, name := range []string{"background=", "foreground=", "refresh=", "unicode", "mode=", "tooltip=", "fileencoding=", "inputencoding="} {
		if i := idx(name); i <= last {
			t.Errorf("%s is on line %d, before the end of nvi's options (%d)", name, i, last)
		}
	}
	// The first row is nvi's: five columns of 16.
	if want := "noaltwerase     noextended      mesg            report=5        term="; !strings.HasPrefix(out[0], want) {
		t.Errorf("first row = %q, want %q", out[0], want)
	}

	drive(e, ":set\r")
	if e.scr.msg != `term=""` && !strings.HasPrefix(e.scr.msg, "term=") {
		t.Errorf(":set = %q, want just term", e.scr.msg)
	}
}

// D149: with warn set and the buffer modified, "File modified since last
// write." heads the output of :!cmd, and :!cmd always waits for a key, even
// with no output.
func TestBangWarnAndWait(t *testing.T) {
	e, _, _ := newTestEngine(t, "abc\n")
	e.Resize(9, 80)
	drive(e, "x:!echo hi\r")
	lines, _, prompt := page(e)
	if !slices.Equal(lines, []string{"File modified since last write.", "hi"}) || prompt != promptLastPage {
		t.Fatalf(":!echo hi: lines %q prompt %q", lines, prompt)
	}
	drive(e, " ")

	drive(e, ":!true\r")
	lines, _, prompt = page(e)
	if !slices.Equal(lines, []string{"File modified since last write."}) || prompt != promptLastPage {
		t.Fatalf(":!true modified: lines %q prompt %q", lines, prompt)
	}
	drive(e, " ")

	drive(e, ":set nowarn\r:!true\r")
	lines, _, prompt = page(e)
	if len(lines) != 0 || lines == nil || prompt != promptLastPage {
		t.Fatalf(":!true nowarn: lines %q prompt %q, want an empty page that waits", lines, prompt)
	}
	drive(e, "x")
	if got := string(e.scr.lineRunes(1)); got != "bc" {
		t.Fatalf("the key that ends the wait ran as a command: line = %q", got)
	}
}

// D204, D291: ^C on the : / ? lines cancels the line and says
// "Interrupted"; the cursor stays where it was (the user's decision for
// D291). ^C at command level also rings the bell (nvi v_cmd).
func TestInterruptOnPromptLines(t *testing.T) {
	for _, pfx := range []string{":", "/", "?"} {
		e, fe, _ := newTestEngine(t, "alpha beta gamma\nline two\n")
		drive(e, "5l"+pfx+"foo")
		bells := fe.bells
		ctrlKey(e, 'c')
		if e.scr.mode != ModeCommand || e.scr.msg != "Interrupted" || e.scr.msgKind != MsgError {
			t.Errorf("%s^C: mode %v msg %q kind %v", pfx, e.scr.mode, e.scr.msg, e.scr.msgKind)
		}
		if fe.bells != bells {
			t.Errorf("%s^C rang the bell", pfx)
		}
		drive(e, "x")
		if got := string(e.scr.lineRunes(1)); got != "alphabeta gamma" {
			t.Errorf("%s^C then x: line = %q, want the cursor kept on column 5", pfx, got)
		}
	}

	e, fe, _ := newTestEngine(t, "abc\n")
	ctrlKey(e, 'c')
	if e.scr.msg != "Interrupted" || fe.bells != 1 {
		t.Errorf("command-level ^C: msg %q bells %d", e.scr.msg, fe.bells)
	}
}

// D204: ^C (or q) at a "[q to quit]" prompt ends the listing and says
// "Interrupted" (nvi vs_wait sets the interrupt flag).
func TestInterruptAtMorePrompt(t *testing.T) {
	for _, key := range []string{"\x03", "q"} {
		e := numberedEngine(t, 60)
		drive(e, ":%p\r")
		if _, _, prompt := page(e); prompt != promptMorePages {
			t.Fatalf("prompt = %q", prompt)
		}
		if key == "\x03" {
			ctrlKey(e, 'c')
		} else {
			drive(e, key)
		}
		if lines, _, _ := page(e); lines != nil {
			t.Fatalf("%q: the listing goes on: %q", key, lines)
		}
		if e.scr.msg != "Interrupted" || e.scr.msgKind != MsgError {
			t.Errorf("%q: msg %q kind %v", key, e.scr.msg, e.scr.msgKind)
		}
	}
}

// D204: in ex mode an interrupt while a/i/c text is read ends the input
// with "Interrupted"; at the ":" prompt it does nothing.
func TestExInterrupt(t *testing.T) {
	e := exModeEngine(t, "a\nb\n", 80)
	if m := e.ExInterrupt(); m != "" {
		t.Errorf("at the prompt: %q", m)
	}
	exOut(t, e, "1a", "new")
	if m := e.ExInterrupt(); m != "Interrupted" {
		t.Errorf("in text input: %q", m)
	}
	if e.scr.exInput != nil {
		t.Fatal("text input still active")
	}
	if got := bufText(e); got != "a\nnew\nb" {
		t.Errorf("buffer = %q", got)
	}
}

// D297: in a split screen the message area is the screen's own rows, and
// the frontends draw it there (OutputBox); the bottom row is in inverse
// video.
func TestSplitOutputInScreen(t *testing.T) {
	e := numberedEngine(t, 30)
	drive(e, ":E\r")
	ctrlKey(e, 'w') // to the top screen
	top := e.scr
	if top.roff != 0 {
		t.Fatalf("top screen roff = %d", top.roff)
	}
	drive(e, ":1,20p\r")
	a := top.marea
	if a == nil || a.rows != top.rows+1 || a.cols != top.cols {
		t.Fatalf("area = %+v, want %dx%d", a, top.rows+1, top.cols)
	}
	lines, _, prompt := page(e)
	if prompt != promptMorePages || len(lines) != top.rows {
		t.Fatalf("first page: %d lines %q, prompt %q", len(lines), lines, prompt)
	}
	x, y, w, bottom, split := OutputBox(e.curView(), 80, 24)
	if x != 0 || y != 0 || w != 80 || bottom != top.rows || !split {
		t.Fatalf("OutputBox = %d %d %d %d %v", x, y, w, bottom, split)
	}
}
