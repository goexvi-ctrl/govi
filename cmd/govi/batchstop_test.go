package main

import (
	"os"
	"testing"
)

// TestRun_exBatchStops: commands that fail in nvi stop a batch script with
// exit status 1. A failing filter read or write (D301) reports the utility's
// status; :r ! prints its "!" first. A tag-stack command on an empty stack
// fails with an M_INFO message (D321), which a script does not show.
func TestRun_exBatchStops(t *testing.T) {
	cases := []struct {
		name   string
		script string
		code   int
		stdout string
	}{
		{"write-filter", "w !false\n1p\n", 1, "script, 1: false: exited with status 1\n"},
		{"write-filter-output", "w !cat; exit 2\n1p\n", 1, "a\nb\nscript, 1: cat; exit 2: exited with status 2\n"},
		{"read-filter", "r !false\n1p\n", 1, "!\nscript, 1: false: exited with status 1\n"},
		{"read-filter-ok", "r !echo x\n%p\n", 0, "!\na\nb\nx\n"},
		{"bang-goes-on", "!false\n1p\n", 0, "script, 1: false: exited with status 1\na\n"},
		{"tagpop", "tagpop\n1p\n", 1, ""},
		{"tagpop-bar", "tagpop|1p\n1p\n", 1, "script, 1: Ex command failed: pending commands discarded\n"},
		{"tagprev-goes-on", "tagprev\n1p\n", 0, "a\n"},
		{"unmap", "unmap x\n1p\n", 1, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			file := writeFixture(t, "a\nb\n")
			code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", file}, false, c.script)
			if code != c.code {
				t.Errorf("exit %d, want %d (stderr %q)", code, c.code, stderr)
			}
			if stdout != c.stdout {
				t.Errorf("stdout %q, want %q", stdout, c.stdout)
			}
			// A stopped script never reaches a write: the file is as it was.
			if got, err := os.ReadFile(file); err != nil || string(got) != "a\nb\n" {
				t.Errorf("file %q, %v", got, err)
			}
		})
	}
}
