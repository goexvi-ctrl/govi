package engine

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// D191: the report option. Each case's status-row text is what the nvi
// oracle shows for the same keys (common/msg.c mod_rpt, reached from
// vs_resolve after each vi command and after a colon command).
func TestReportOption(t *testing.T) {
	nl20 := numberedLines(20)
	nl8 := numberedLines(8)
	para := "a\nb\nc\nd\ne\nf\ng\nh\n\nx\n"
	r0 := ":set report=0\r"
	r1 := ":set report=1\r"
	cases := []struct{ content, keys, msg string }{
		{nl20, "10dd", "10 lines deleted"},
		{nl8, "6dd", "6 lines deleted"},
		{nl8, "5dd", ""},
		{nl8, "6yy", "6 lines yanked"},
		{nl8, "6>>", "6 lines shifted"},
		{nl8, "6>>u6<<", "6 lines shifted"},
		{nl8, "6J", "6 lines joined"},
		{nl20, "99J", "20 lines joined"},
		{nl8, "dGu", "8 lines added"},
		{nl8, "6!!sort\r", "6 lines added; 6 lines deleted"},
		{nl20, "2d3j", "7 lines deleted"},
		{nl20, "2y3y", "6 lines yanked"},
		{nl20, "yG", "20 lines yanked"},
		{para, "d}", "8 lines deleted"},
		{para, "d/^$\r", "8 lines deleted"},
		{nl20, ":%s/line/x/\r", "20 lines changed"},
		{nl20, ":set report=2\r3dd", "3 lines deleted"},
		{nl20, r0 + "dd", "1 line deleted"},
		{nl20, r1 + "yy", "1 line yanked"},
		{nl20, r1 + "dd", ""},
		{nl20, r1 + ":2,3d\r", "2 lines deleted"},
		{nl20, r1 + ":2,3co0\r", "2 lines added"},
		{nl20, r1 + ":2,3m$\r", "2 lines moved"},
		{nl20, r1 + ":1,3j\r", "3 lines joined"},
		{nl20, r1 + ":2,3>\r", "2 lines shifted"},
		{nl20, r1 + ":2,3s/e/X/\r", "2 lines changed"},
		{nl20, r1 + ":g/e/d\r", "20 lines deleted"},
		{nl20, r1 + ":2,3!tr a-z A-Z\r", "2 lines added; 2 lines deleted"},
		{nl20, ":%d\r:u\r", "20 lines added"},
		{"a/b\nc\nd\ne\nf\ng\nh\n", ":v/a\\/b/s/$/!/\r", "6 lines changed"},
		{nl20, "6yyp", "6 lines added"},
		{nl20, ":2,9y\r", ""}, // :yank does not count
		{nl20, ":2,9y\r:pu\r", "8 lines added"},
		{nl20, "6dd.", "6 lines deleted"},
		{nl20, "6dduu", "6 lines deleted"},
		{nl20, r0 + "x", ""},
		{nl20, r0 + "5~", ""},
		{nl20, r0 + "ccX\x1b", "1 line deleted"},
		{nl20, "6ccX\x1b", "6 lines deleted"},
		{nl20, "6ccX", ""}, // not until the text input ends
		{nl20, r0 + "oabc\x1bu", "1 line changed; 1 line deleted"},
		{nl20, r0 + "oabc\x1buu", "1 line added; 1 line changed"},
		{nl20, r0 + "ccX\x1bu", "1 line added; 1 line changed; 1 line deleted"},
		{nl20, r0 + "Ju", "1 line added; 1 line changed"},
		{nl20, r0 + "xjxU", "1 line changed"},
		{nl20, r0 + "yy3p", "3 lines added"},
		{nl20, r0 + "yl3p", "1 line changed"},
		{"ab\ncd\nef\n", r0 + "$y2wjP", "1 line added; 1 line changed"},
		{"ab\ncd\nef\n", r0 + "$d2w", "1 line deleted"},
		{"ab\ncd\nef\n", r0 + "$y2w:pu\r", "1 line added; 1 line changed"},
		{nl20, r0 + ":r !echo hi\r", "1 line added"},
		{nl20, r0 + ":s/ /\x16\r/\r", "1 line added; 1 line changed"},
		{nl20, r0 + ":1,3s/l/L/c\ryny", "2 lines changed"},
		{nl20, r0 + ":1,3s/l/L/c\ryq", "Interrupted; 1 line changed"},
		{nl20, r0 + "c/line 3\rX\x1b", "2 lines deleted"},
		{nl20, r0 + "~", ""},
		{nl20, r0 + "rx", ""},
		{nl20, r0 + "Y", "1 line yanked"},
		{nl20, r0 + ">j", "2 lines shifted"},
		{nl20, r0 + "SX\x1b", "1 line deleted"},
		{nl20, r0 + "CX\x1b", ""},
		// A map reports once, at its end.
		{nl20, ":map X 3dd3dd\rX", "6 lines deleted"},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, c.content)
		e.Resize(24, 80)
		driveTerm(e, c.keys)
		if e.scr.msg != c.msg {
			t.Errorf("%q: msg %q, want %q", c.keys, e.scr.msg, c.msg)
		}
	}
}

// D191: a colon command that leaves a message and changes lines shows the
// two on lines of their own, then waits (nvi vs_ex_resolve, then
// vs_resolve's mod_rpt and SCROLL_W wait).
func TestReportAfterColonOutput(t *testing.T) {
	e, _, _ := newTestEngine(t, numberedLines(20))
	e.Resize(24, 80)
	drive(e, ":set report=1\r:2,3d|=\r")
	v := view{e.scr}
	got := v.PendingOutput()
	if len(got) < 2 || got[len(got)-2] != "18" || got[len(got)-1] != "2 lines deleted" ||
		v.PendingOutputPrompt() != promptContinue {
		t.Fatalf("output %q prompt %q, want [... 18, 2 lines deleted] %q", got, v.PendingOutputPrompt(), promptContinue)
	}
}

// D191: ex mode reports after each command, before its autoprint, every
// command of a '|' list and of a :g too; batch mode never reports.
func TestReportExMode(t *testing.T) {
	cases := []struct {
		cmd  string
		want []string
	}{
		{"1,6d|1,6d", []string{"6 lines deleted", "line 7", "6 lines deleted", "line 13"}},
		{"1,6co$", []string{"6 lines added", "line 6"}},
		{"%s/l/L/", []string{"20 lines changed", "Line 20"}},
		{"g/line/d", nil}, // one line at a time: never more than report
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, numberedLines(20))
		e.EnterEx()
		e.TakeMessage()
		out := e.ExFeedLine(c.cmd)
		if strings.Join(out, "|") != strings.Join(c.want, "|") {
			t.Errorf("%q: output %q, want %q", c.cmd, out, c.want)
		}
	}
	e, _, _ := newTestEngine(t, numberedLines(20))
	e.SetBatchMode()
	e.EnterEx()
	e.TakeMessage()
	if out, _ := e.ExBatchLine("1,10d"); len(out) != 0 {
		t.Errorf("batch 1,10d: output %q, want none", out)
	}
	if e.scr.msg != "" || e.scr.modRpt() != "" {
		t.Errorf("batch 1,10d left msg %q or counts", e.scr.msg)
	}
}

// D191 / D211 / D296: :r file says "name: N lines, M characters" (nvi
// ex_readfp; the count of bytes without the newlines, "lines" even for
// one), not a line-count report.
func TestReadFileMessage(t *testing.T) {
	e, _, path := newTestEngine(t, numberedLines(3))
	dir := path[:strings.LastIndex(path, "/")]
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(dir+"/"+name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("b.txt", "abcd\nefgh\n")
	write("fa1", "x\n")
	var big strings.Builder
	for i := 1; i <= 60; i++ {
		fmt.Fprintf(&big, "big %d\n", i)
	}
	write("big.txt", big.String())
	for _, c := range []struct{ cmd, msg string }{
		{":r " + dir + "/b.txt\r", dir + "/b.txt: 2 lines, 8 characters"},
		{":r " + dir + "/fa1\r", dir + "/fa1: 1 lines, 1 characters"},
		{":r " + dir + "/big.txt\r", dir + "/big.txt: 60 lines, 351 characters"},
	} {
		drive(e, c.cmd)
		if e.scr.msg != c.msg {
			t.Errorf("%q: msg %q, want %q", c.cmd, e.scr.msg, c.msg)
		}
	}
}
