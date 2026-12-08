package engine

import (
	"os"
	"path/filepath"
	"testing"
)

// msgCase drives keys from content and checks the buffer, the status
// message and the bell count, each as the nvi oracle shows them.
type msgCase struct {
	name, content, keys, want, msg string
	bells                          int
}

func runMsgCases(t *testing.T, cases []msgCase) {
	t.Helper()
	for _, c := range cases {
		e, fe, _ := newTestEngine(t, c.content)
		driveTerm(e, c.keys)
		if got := bufText(e); got != c.want {
			t.Errorf("%s: text %q, want %q", c.name, got, c.want)
		}
		if e.scr.msg != c.msg {
			t.Errorf("%s: msg %q, want %q", c.name, e.scr.msg, c.msg)
		}
		if fe.bells != c.bells {
			t.Errorf("%s: %d bells, want %d", c.name, fe.bells, c.bells)
		}
	}
}

// D199: J on the last line and # with a bad character.
func TestJoinAndIncrementMessages(t *testing.T) {
	runMsgCases(t, []msgCase{
		{"GJ", "a\nb\n", "GJ", "a\nb", "No following lines to join", 0},
		{"3GJ", "a\nb\nc\n", "3GJ", "a\nb\nc", "No following lines to join", 0},
		{"J", "a\nb\n", "J", "a b", "", 0},
		{"#x", "x 5\n", "w#x", "x 5", "Usage: [count]# +|-|#", 0},
		{"#+", "x 5\n", "w#+", "x 6", "", 0},
	})
}

// D202: the empty-buffer and @ messages; none rings the bell.
func TestBufferEmptyMessages(t *testing.T) {
	runMsgCases(t, []msgCase{
		{"p", "a\n", "p", "a", "The default buffer is empty", 0},
		{`"bp`, "a\n", `"bp`, "a", "Buffer b is empty", 0},
		{`"Bp`, "a\n", `"Bp`, "a", "Buffer B is empty", 0},
		{`"^Ap`, "a\n", "\"\x01p", "a", "Buffer ^A is empty", 0},
		{"@b", "a\n", "@b", "a", "Buffer b is empty", 0},
		{"@B", "a\n", "@B", "a", "Buffer B is empty", 0},
		{"@!", "a\n", "@!", "a", "Buffer ! is empty", 0},
		{"@ ", "a\n", "@ ", "a", "Buffer   is empty", 0},
		{"@^A", "a\n", "@\x01", "a", "Buffer ^A is empty", 0},
		{"@DEL", "a\n", "@\x7f", "a", "Buffer ^? is empty", 0},
		{"@1", "a\n", "@1", "a", "Buffer 1 is empty", 0},
		{`@"`, "a\n", `@"`, "a", `Buffer " is empty`, 0},
		{"@@", "a\n", "@@", "a", "No previous buffer to execute", 0},
		{"@*", "a\n", "@*", "a", "No previous buffer to execute", 0},
		// The name is recorded before the buffer is looked at, so @@
		// names it again (nvi's v_at reports ^@ here, an nvi bug).
		{"@b@@", "a\n", "@b@@", "a", "Buffer b is empty", 0},
		{":@b", "a\n", ":@b\r", "a", "Buffer b is empty.", 0},
		{":pu b", "a\n", ":pu b\r", "a", "Buffer b is empty.", 0},
		{":pu ^A", "a\n", ":pu \x16\x01\r", "a", "Buffer ^A is empty.", 0},
	})
}

// D271: ^@ typed first in an insert replays the previous input and ends
// the insert, so a following <escape> rings the bell in command mode.
// Elsewhere ^@ enters a NUL.
func TestInsertNulReplay(t *testing.T) {
	runMsgCases(t, []msgCase{
		{"o^@", "F\n", "ifoo\x1bo\x00\x1b", "fooF\nfoo", "", 1},
		{"3o^@ esc", "F\n", "3ifoo\x1bo\x00\x1b", "foofoofooF\nfoo", "", 1},
		{"no previous", "F\n", "3i\x00\x1b", "F", "", 1},
		{"o^@x", "F\n", "ifoo\x1bo\x00x", "fooF\nfo", "", 0},
		{"3a^@", "F\n", "ifoo\x1b3a\x00", "foofoofoofooF", "", 0},
		{"3o^@", "F\n", "ifoo\x1b3o\x00", "fooF\nfoo\nfoo\nfoo", "", 0},
		// The keys go in again as typed.
		{"multiline", "F\n", "ifoo\rbar\x1bo\x00", "foo\nbarF\nfoo\nbar", "", 0},
		{"erase", "F\n", "iabx\bc\x1bo\x00", "abcF\nabc", "", 0},
		{"^W", "a b c\n", "A x y\x17z\x1bo\x00", "a b c x z\n x z", "", 0},
		// An empty insert is the previous input too.
		{"empty previous", "F\n", "ifoo\x1ba\x1bo\x00", "fooF\n", "", 0},
		{"R", "F\nghijk\n", "ifoo\x1bjR\x00", "fooF\nghfoo", "", 0},
		{"dot", "F\n", "ifoo\x1bo\x00j.", "fooF\nfoo\nfoo", "", 1},
		{"mid", "F\n", "ifoo\x1bix\x00y\x1b", "fox\x00yoF", "", 0},
		{"quoted", "F\n", "ifoo\x1bo\x16\x00\x1b", "fooF\n\x00", "", 0},
	})
}

// After an arrow key the insert is a new input: ^@ replays what was typed
// before the arrow.
func TestInsertNulReplayAfterArrow(t *testing.T) {
	e, _, _ := newTestEngine(t, "F\n")
	driveTerm(e, "ifoo\x1bobar")
	e.Input(KeyEvent{Key: KeyLeft})
	driveTerm(e, "\x00")
	if got, want := bufText(e), "fooF\nbabarr"; got != want || e.vi.inserting {
		t.Errorf("got %q inserting %v, want %q and command mode", got, e.vi.inserting, want)
	}
}

// D294: :ab with one word, and with no abbreviations.
func TestAbbreviateMessages(t *testing.T) {
	runMsgCases(t, []msgCase{
		{":ab x", "a\n", ":ab x\r", "a", "Usage: ab[brev] [word replace].", 0},
		{":ab", "a\n", ":ab\r", "a", "No abbreviations to display.", 0},
		{":ab blanks", "a\n", ":ab   \r", "a", "No abbreviations to display.", 0},
	})
	e, _, _ := newTestEngine(t, "a\n")
	driveTerm(e, ":ab foo foobar\r:ab\r")
	if e.scr.msg == "No abbreviations to display." {
		t.Errorf(":ab with an abbreviation defined says there are none")
	}
}

// D300: a :s count past an unsigned long overflows.
func TestSubstCountOverflow(t *testing.T) {
	three := "line 1\nline 2\nline 3\n"
	runMsgCases(t, []msgCase{
		{"overflow", three, ":s/l/L/ 99999999999999999999\r", "line 1\nline 2\nline 3", "Count overflow.", 0},
		{"ULONG_MAX+1", three, ":s/l/L/ 18446744073709551616\r", "line 1\nline 2\nline 3", "Count overflow.", 0},
		{"& overflow", three, ":s/l/L/\r:2& 99999999999999999999\r", "Line 1\nline 2\nline 3", "Count overflow.", 0},
		{"ULONG_MAX", three, ":s/l/L/ 18446744073709551615\r", "Line 1\nLine 2\nLine 3", "", 0},
		{"past int64", three, ":2s/l/L/ 9223372036854775808\r", "line 1\nLine 2\nLine 3", "", 0},
		{"2", three, ":s/l/L/ 2\r", "Line 1\nLine 2\nline 3", "", 0},
	})
}

// D211: the write messages name the file as given after expansion, not
// its base name; :w>> to a missing file is a "new file"; a name too long
// for the row loses leading components to "...".
func TestWriteMessages(t *testing.T) {
	e, _, path := newTestEngine(t, "line 1\nline 2\nline 3\n")
	e.Resize(24, 200)
	dir := filepath.Dir(path)
	t.Setenv("HOME", dir)
	for _, c := range []struct{ cmd, msg string }{
		{":w>> " + dir + "/new.txt\r", dir + "/new.txt: new file: 3 lines, 21 characters."},
		{":w>> " + dir + "/new.txt\r", dir + "/new.txt: appended: 3 lines, 21 characters."},
		{":w ~/tt.txt\r", dir + "/tt.txt: new file: 3 lines, 21 characters."},
		{":2,3w " + dir + "/r.txt\r", dir + "/r.txt: new file: 2 lines, 14 characters."},
		{":w\r", path + ": 3 lines, 21 characters."},
	} {
		driveTerm(e, c.cmd)
		if e.scr.msg != c.msg {
			t.Errorf("%q: msg %q, want %q", c.cmd, e.scr.msg, c.msg)
		}
	}

	long := dir + "/aaaaaaaaaaaaaaaaaaaa/bbbbbbbbbbbbbbbbbbbb"
	if err := os.MkdirAll(long, 0o755); err != nil {
		t.Fatal(err)
	}
	e.Resize(24, 80)
	driveTerm(e, ":w "+long+"/c.txt\r")
	if want := ".../bbbbbbbbbbbbbbbbbbbb/c.txt: new file: 3 lines, 21 characters."; e.scr.msg != want {
		t.Errorf("long name: msg %q, want %q", e.scr.msg, want)
	}
}

// D211: in vi mode :vi[sual] with no file edits the current file again, as
// :edit does.
func TestVisualReedits(t *testing.T) {
	e, _, _ := newTestEngine(t, "line 1\nline 2\nline 3\n")
	driveTerm(e, ":e\r")
	want := e.scr.msg
	for _, cmd := range []string{":vi\r", ":visual\r", "j:vi\r"} {
		e.scr.msg = ""
		driveTerm(e, cmd)
		if e.scr.msg != want {
			t.Errorf("%q: msg %q, want %q", cmd, e.scr.msg, want)
		}
	}
	if e.scr.cursor.Line != 2 {
		t.Errorf("j:vi: cursor %v, want line 2", e.scr.cursor)
	}
	driveTerm(e, "x:vi\r")
	if bufText(e) != "line 1\nine 2\nline 3" || e.scr.msg == want {
		t.Errorf(":vi on a modified file: %q msg %q, want it refused", bufText(e), e.scr.msg)
	}
	driveTerm(e, ":vi!\r")
	if got := bufText(e); got != "line 1\nline 2\nline 3" {
		t.Errorf(":vi!: %q, want the file again", got)
	}
}

// D202: a failed @ drops its count; it does not carry over to the next
// command (nvi v_at pushes the count only when the buffer runs).
func TestFailedAtDropsCount(t *testing.T) {
	for _, c := range []struct {
		keys string
		line int64
	}{
		{"3@zj", 2},
		{"3@@j", 2},
		// Inside a buffer: 3@z fails, then j and the <newline> run.
		{"o3@zj\x1b\"add1G@a", 3},
	} {
		e, _, _ := newTestEngine(t, "1\n2\n3\n4\n5\n6\n")
		driveTerm(e, c.keys)
		if e.scr.cursor.Line != c.line {
			t.Errorf("%q: cursor %v, want line %d", c.keys, e.scr.cursor, c.line)
		}
	}
}
