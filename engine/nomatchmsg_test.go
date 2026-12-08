package engine

import "testing"

// D198: the no-match, no-previous-RE and RE error messages use nvi's words.
// ex_subst.c s() says "No match found" when nothing in the range matched;
// ex_emsg EXM_NOPREVRE is "No previous regular expression" (for & and :&, and
// for :s with an empty pattern, where the search code would say "No previous
// search pattern"); re_error is "RE error: " and Spencer's regerror text with
// no period, the error being the first one Spencer's parser meets.
//
// nvi's vi screen ends the last message of a colon command with a period
// (vs_ex_resolve); govi does not do that yet (D192), so the colon-command
// texts here have none.
func TestNviMessageWording(t *testing.T) {
	cases := []struct{ keys, msg string }{
		// A colon command's last message gets a period in vi (D192); a vi
		// command's (&, /) does not.
		{":s/zzz/X/\r", "No match found."},
		{":%s/zzz/X/\r", "No match found."},
		{":s/zzz/X/c\r", "No match found."},
		{":s/foo/X/\x1b", "No match found."},
		{":g/fox/s/zzz/X/\r", ""}, // inside :g a line with no match is no error
		{"&", "No previous regular expression"},
		{":&\r", "No previous regular expression."},
		{":s//X/\r", "No previous regular expression."},
		{"/\\(\r", "RE error: parentheses not balanced"},
		{"/a\\{\r", "RE error: invalid repetition count(s)"},
		{"/a\\{1\r", "RE error: braces not balanced"},
		{"/a\\{2,1\\}\r", "RE error: invalid repetition count(s)"},
		{"/[a\r", "RE error: brackets ([ ]) not balanced"},
		{"/\\(a\\)\\2\r", "RE error: invalid backreference number"},
		{"/a**\r", "RE error: repetition-operator operand invalid"},
		{":s/\\(/x/\r", "RE error: parentheses not balanced."},
		{":s/a\\{/x/\r", "RE error: invalid repetition count(s)."},
		{":set extended\r/(\r", "RE error: parentheses not balanced"},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, rxS)
		drive(e, c.keys)
		if e.scr.msg != c.msg {
			t.Errorf("%q: msg %q, want %q", c.keys, e.scr.msg, c.msg)
		}
	}
}

// D198: in ex mode the same texts come back from the command.
func TestNviMessageWordingEx(t *testing.T) {
	cases := []struct{ cmd, msg string }{
		{"s/zzz/X/", "No match found"},
		{"s//X/", "No previous regular expression"},
		{"&", "No previous regular expression"},
		{"g/\\(/d", "RE error: parentheses not balanced"},
		{"v/a\\{/d", "RE error: invalid repetition count(s)"},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, rxS)
		e.EnterEx()
		e.TakeMessage()
		out := e.ExFeedLine(c.cmd)
		if len(out) != 1 || out[0] != c.msg {
			t.Errorf("%q: output %q, want [%q]", c.cmd, out, c.msg)
		}
	}
}
