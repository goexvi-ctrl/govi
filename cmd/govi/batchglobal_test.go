package main

import (
	"os"
	"strings"
	"testing"
)

// D466: a script whose :g body quits or switches files exits 1. The write
// in the body has already happened. The next script line does not run.
func TestRun_exBatchGlobalFileScreen(t *testing.T) {
	file := writeFixture(t, "hello\nworld\n")
	code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", file}, false,
		"g/h/s/h/j/|w|q\n")
	if code != 1 {
		t.Fatalf("exit %d, want 1 (stderr %q stdout %q)", code, stderr, stdout)
	}
	for _, want := range []string{
		"script, 1: Global/v command running when the file/screen changed",
		"script, 1: Ex command failed: pending commands discarded",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout %q, missing %q", stdout, want)
		}
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != "jello\nworld\n" {
		t.Fatalf("file %q %v, want jello/world", got, err)
	}

	file = writeFixture(t, "hello\nworld\n")
	code, stdout, _ = runBatchIO(t, "goex", []string{"-s", file}, false, "g/h/q\n1p\n")
	if code != 1 {
		t.Fatalf("g/h/q exit %d, want 1 (%q)", code, stdout)
	}
	if strings.Contains(stdout, "hello") {
		t.Fatalf("1p ran: %q", stdout)
	}
	if got, _ := os.ReadFile(file); string(got) != "hello\nworld\n" {
		t.Fatalf("file %q", got)
	}
}
