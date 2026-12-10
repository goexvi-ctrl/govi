package engine

import (
	"strings"
	"testing"
)

// TestExBufferBang covers D286: :delete and :yank have no force flag (nvi
// ex/ex_cmd.c syntax "bca1" and "bca"), so the '!' after them names buffer
// !, as any character but a digit names a buffer in an ex command (ex/ex.c
// ex_cmd, the "b" syntax). Expected results are nvi's.
func TestExBufferBang(t *testing.T) {
	for _, c := range []struct {
		cmds []string
		want string
		line int64
	}{
		{[]string{"1ya *", "2pu *"}, "a\nb\na\nc", 3},
		{[]string{"1ya!", "2pu!"}, "a\nb\na\nc", 3},
		{[]string{"1ya !", "2pu !"}, "a\nb\na\nc", 3},
		{[]string{"1d!", "2pu!"}, "b\nc\na", 3},
		{[]string{"1d!", "1pu"}, "b\na\nc", 2}, // the default buffer too
		{[]string{"2d *", "pu *"}, "a\nc\nb", 3},
		{[]string{"2ya ~", "pu ~"}, "a\nb\nb\nc", 2},
		{[]string{"1,2ya! 1", "$pu!"}, "a\nb\nc\nb", 4}, // buffer !, then a count
	} {
		e, _, _ := newTestEngine(t, "a\nb\nc\n")
		for _, cmd := range c.cmds {
			typeColon(e, cmd)
			if e.scr.msgKind == MsgError {
				t.Errorf("%q: :%s failed: %q", c.cmds, cmd, e.scr.msg)
			}
		}
		if got := bufText(e); got != c.want {
			t.Errorf("%q: got %q, want %q", c.cmds, got, c.want)
		}
		if e.scr.cursor.Line != c.line {
			t.Errorf("%q: cursor line %d, want %d", c.cmds, e.scr.cursor.Line, c.line)
		}
	}
	// ":d!" no longer cuts into the default buffer only: buffer ! is empty
	// until it is named.
	e, _, _ := newTestEngine(t, "a\nb\nc\n")
	typeColon(e, "1ya")
	typeColon(e, "pu!")
	if e.scr.msg != "Buffer ! is empty." {
		t.Errorf(":pu! with buffer ! empty: message %q", e.scr.msg)
	}
}

// TestViBufferUsage covers D290: a buffer before a vi command that takes
// none goes to the command's usage message and the command does not run
// (nvi vi/vi.c v_cmd "Illegal buffer": no V_OBUF in vikeys[]). The keys
// after it run as new commands. Only P X c d p s x y C D S Y and '.' take a
// buffer. Expected results are nvi's (goterm probes).
func TestViBufferUsage(t *testing.T) {
	const fx = "alpha beta gamma\nline two\nthree\n"
	const same = "alpha beta gamma\nline two\nthree"
	for _, c := range []struct {
		keys, want, msg string
		line            int64
		col             int
	}{
		{"\"aj", same, "Usage: [count]j", 1, 0},
		{"\"aw", same, "Usage: [count]w", 1, 0},
		{"\"a>>", same, "", 1, 0}, // the second > waits for its motion
		{"\"a>", same, "Usage: [count]>[count]motion", 1, 0},
		{"\"aJ", same, "Usage: [count]J", 1, 0},
		{"\"ar", same, "Usage: [count]r character", 1, 0},
		{"\"arx", "lpha beta gamma\nline two\nthree", "", 1, 0},
		{"\"ai", same, "Usage: [count]i", 1, 0},
		{"\"a#", same, "Usage: [count]# +|-|#", 1, 0},
		{"\"a#+", same, "", 2, 0},
		{"\"a3j", same, "Usage: [count]j", 1, 0},
		{"3\"aj", same, "Usage: [count]j", 1, 0},
		{"\"a0", same, "Usage: 0", 1, 0},
		{"\"a:", same, "Usage: :command [| command] ..", 1, 0},
		{"\"a/", same, "Usage: /RE[/ offset]", 1, 0},
		{"\"aZ", same, "Usage: ZZ", 1, 0},
		{"\"a@", same, "Usage: @buffer", 1, 0},
		{"\"am", same, "Usage: m[a-z]", 1, 0},
		{"\"a&", same, "Usage: &", 1, 0},
		{"\"a\r", same, "Usage: [count]^M", 1, 0},
		{"\"a\x7f", same, "Usage: [count]^H", 1, 0},
		{"\"aq", same, "q isn't a vi command", 1, 0},
		// The commands that take a buffer still do.
		{"\"ax\"aP", "alpha beta gamma\nline two\nthree", "", 1, 0},
		{"\"aYj\"ap", "alpha beta gamma\nline two\nalpha beta gamma\nthree", "", 3, 0},
		{"\"aD\"ap", "alpha beta gamma\nline two\nthree", "", 1, 0},
	} {
		e, _, _ := newTestEngine(t, fx)
		drive(e, c.keys)
		if got := bufText(e); got != c.want {
			t.Errorf("%q: got %q, want %q", c.keys, got, c.want)
		}
		curAt(t, e, c.line, c.col, c.keys)
		if e.scr.msg != c.msg {
			t.Errorf("%q: message %q, want %q", c.keys, e.scr.msg, c.msg)
		}
	}
}

// TestViBufferUsageCtrl covers D290 for the control-key commands: "a^Z
// reports "Usage: ^Z" and does not suspend; "a^G and "a^B report their
// usage too; and <PageDown>, nvi's ^F map, reports ^F's.
func TestViBufferUsageCtrl(t *testing.T) {
	e, fe, _ := newTermSuspendEngine(t, "one\ntwo\n")
	drive(e, "\"a")
	e.Input(KeyEvent{Rune: 'z', Mods: ModCtrl})
	if fe.stops != 0 {
		t.Errorf("\"a^Z suspended the editor")
	}
	if e.scr.msg != "Usage: ^Z" {
		t.Errorf("\"a^Z: message %q", e.scr.msg)
	}
	for _, c := range []struct {
		ev  KeyEvent
		msg string
	}{
		{KeyEvent{Rune: 'g', Mods: ModCtrl}, "Usage: ^G"},
		{KeyEvent{Rune: 'b', Mods: ModCtrl}, "Usage: [count]^B"},
		{KeyEvent{Key: KeyPageDown}, "Usage: [count]^F"},
		{KeyEvent{Rune: 'x', Mods: ModCtrl}, "^X isn't a vi command"},
	} {
		e, _, _ := newTestEngine(t, "one\ntwo\n")
		drive(e, "\"a")
		e.Input(c.ev)
		if e.scr.msg != c.msg {
			t.Errorf("\"a %+v: message %q, want %q", c.ev, e.scr.msg, c.msg)
		}
		curAt(t, e, 1, 0, "\"a ctrl")
	}
}

// TestSetQuotedTrailingBlank covers D425: a blank quoted by a backslash, ^V
// or ^Q at the end of a :set value is kept (nvi splits the words, an escape
// quoting the next character, before ex_cmd skips trailing blanks), and on
// the vi screen the value shows its tab as a space (vi/vs_msg.c vs_output).
// Expected results are nvi's.
func TestSetQuotedTrailingBlank(t *testing.T) {
	// The command line as it reaches the ex parser.
	for _, c := range []struct {
		line, want string
	}{
		{"set filec=\\\t", "\t"},
		{"set filec=\x16\t", "\t"},
		{"set filec=\x11\t", "\t"}, // ^Q quotes as ^V does (D366)
		{"set filec=x\\\ty", "x\ty"},
		{"set filec=\\ ", " "},
		{"set filec=\\\t   ", "\t"}, // unquoted blanks after it still drop
		{"set filec=\\\t ai", "\t"}, // and still split the words
		{"set filec=x \t", "x"},
	} {
		e, _, _ := newTestEngine(t, "a\n")
		if err := e.exExecute(c.line); err != nil {
			t.Errorf("%q: %v", c.line, err)
		}
		if got := e.scr.opts.Str("filec"); got != c.want {
			t.Errorf("%q: filec %q, want %q", c.line, got, c.want)
		}
	}
	// Typed on the colon line: ^V enters the next key, so "\ ^V <Tab>" and
	// "^V ^V ^V <Tab>" put "\<Tab>" and "^V<Tab>" on the line; a bare
	// "^V <Tab>" puts only a tab there, which is no part of the value.
	for _, c := range []struct {
		keys, want string
	}{
		{"set filec=\\\x16\t", "\t"},
		{"set filec=\x16\x16\x16\t", "\t"},
		{"set filec=\x16\t", ""},
	} {
		e, _, _ := newTestEngine(t, "a\n")
		typeColon(e, c.keys)
		if got := e.scr.opts.Str("filec"); got != c.want {
			t.Errorf("typed %q: filec %q, want %q", c.keys, got, c.want)
		}
	}
	e, _, _ := newTestEngine(t, "a\n")
	if err := e.exExecute("set filec=x\\\ty ai"); err != nil {
		t.Fatal(err)
	}
	typeColon(e, "set filec? ai?")
	if got, _ := (view{e.scr}).Message(); got != `autoindent      filec="x y"` {
		t.Errorf(":set filec? ai?: shown %q, want the tab as a space", got)
	}
	// In a startup file only ^V is the escape (nvi E_VLITONLY): ^Q is
	// part of the value and the tab after it ends the word.
	if got := setArgsEsc("filec=\x11\t", func(r rune) bool { return r == 0x16 }); strings.Join(got, "|") != "filec=\x11" {
		t.Errorf("setArgs with ^Q under E_VLITONLY: %q", got)
	}
}
