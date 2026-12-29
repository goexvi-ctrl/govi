//go:build unix

package engine

import (
	"strings"
	"testing"
)

func TestRunBangPTY(t *testing.T) {
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	out, err := e.runBangPTY("/bin/sh", "printf 'line1\\nline2\\n'", t.TempDir(), 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "line1") || !strings.Contains(out, "line2") {
		t.Fatalf("output = %q", out)
	}
}

// D526: vi shows the output of :w !cmd as :print shows lines, the empty ones
// too (nvi ex_filter.c filter_ldisplay).
func TestWriteBangOutputLines(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	mustDo(t, e.exExecute(`w !printf 'a\r\n\tb\001\n\n'`))
	want := []string{"a^M", "        b^A", ""}
	if got := e.scr.pendingOutput; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestPresentBangOutputMultiline(t *testing.T) {
	fe := &captureFrontend{}
	e := New(fe, Options{})
	cleanupEngine(t, e)
	e.Resize(10, 40)
	e.presentBangOutput("one\ntwo\nthree")
	if len(e.scr.pendingOutput) != 3 {
		t.Fatalf("pendingOutput = %v", e.scr.pendingOutput)
	}
	if !e.exWaitYes {
		t.Fatal("the output does not wait for a key")
	}
}
