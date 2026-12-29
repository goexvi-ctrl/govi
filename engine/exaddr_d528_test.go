package engine

import "testing"

// D528: \/ and \? are / and ? as ex addresses, with no pattern too, and a
// backslash before anything else is an error (nvi ex/ex.c ex_line).
func TestExAddrBackslash(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\nthree\nfour\n")
	for _, c := range []struct {
		cmd  string
		line int64
		err  string
	}{
		{`\/t/`, 2, ""},
		{`\/`, 3, ""},
		{`\?`, 2, ""},
		{`\?one`, 1, ""},
		{`\/t/+1`, 3, ""},
		{`\&p`, 3, `\ not followed by / or ?`},
		{`1\xp`, 3, `\ not followed by / or ?`},
		{`1\/t/p`, 3, "Illegal address combination"},
	} {
		msg := ""
		if err := e.exExecute(c.cmd); err != nil {
			msg = err.Error()
		}
		if msg != c.err || e.scr.cursor.Line != c.line {
			t.Errorf(":%s: line %d, %q; want line %d, %q", c.cmd, e.scr.cursor.Line, msg, c.line, c.err)
		}
	}
}
