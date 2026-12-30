package engine

import (
	"os"
	"strings"
	"testing"
)

// D567: the message of the autowrite before :!cmd heads the command's output
// in ex, and is not shown in vi, where nvi loses it.
func TestAutowriteBangMessage(t *testing.T) {
	e, fe, path := newTermStubEngine(t, "abc\n")
	e.exExecute("set aw")
	drive(e, "x:!echo hi\r")
	if got := fe.tr.String(); strings.Contains(got, "characters") {
		t.Errorf("vi: terminal %q, want no write message", got)
	}
	drive(e, " ")
	if strings.Contains(e.scr.msg, "characters") {
		t.Errorf("vi: status row %q, want no write message", e.scr.msg)
	}
	if b, _ := os.ReadFile(path); string(b) != "bc\n" {
		t.Errorf("vi: file %q, want it written", b)
	}

	e, fe, _ = newTermStubEngine(t, "abc\n")
	e.exExecute("set aw")
	drive(e, "x")
	e.EnterEx()
	fe.tr.Reset()
	out := e.ExFeedLine("!echo hi")
	if got := fe.tr.String(); !strings.Contains(got, ": 1 lines, 3 characters\n") || strings.Contains(strings.Join(out, "\n"), "characters") {
		t.Errorf("ex: terminal %q, then %q; want the write message before the command", got, out)
	}
}
