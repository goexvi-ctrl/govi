package main

import (
	"strings"
	"testing"
)

// TestBatchSize is nvi's cl_ssize order (D305): the terminal's window size,
// else the terminfo entry's, else 24x80; LINES and COLUMNS override all of
// them, and a value that is not a positive number is ignored.
func TestBatchSize(t *testing.T) {
	noTTY := func() (int, int, bool) { return 0, 0, false }
	tty := func() (int, int, bool) { return 30, 50, true }
	termSize := func(term string) (int, int) {
		switch term {
		case "sun":
			return 34, 80
		case "dumb":
			return 0, 80 // no lines capability
		}
		return 0, 0 // unknown
	}
	cases := []struct {
		name       string
		tty        func() (int, int, bool)
		env        map[string]string
		rows, cols int
	}{
		{"no-term", noTTY, nil, 24, 80},
		{"terminfo", noTTY, map[string]string{"TERM": "sun"}, 34, 80},
		{"terminfo-no-lines", noTTY, map[string]string{"TERM": "dumb"}, 24, 80},
		{"unknown-term", noTTY, map[string]string{"TERM": "zzz"}, 24, 80},
		{"tty-first", tty, map[string]string{"TERM": "sun"}, 30, 50},
		{"columns", noTTY, map[string]string{"TERM": "sun", "COLUMNS": "40"}, 34, 40},
		{"lines", tty, map[string]string{"LINES": "10"}, 10, 50},
		{"both", noTTY, map[string]string{"LINES": " +7", "COLUMNS": "30x"}, 7, 30},
		{"one", noTTY, map[string]string{"LINES": "1", "COLUMNS": "9"}, 1, 9},
		{"zero-ignored", noTTY, map[string]string{"LINES": "0", "COLUMNS": "abc"}, 24, 80},
		{"negative-ignored", tty, map[string]string{"LINES": "-3", "COLUMNS": ""}, 30, 50},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			getenv := func(k string) (string, bool) {
				v, ok := c.env[k]
				return v, ok
			}
			rows, cols := batchSize(c.tty, termSize, getenv)
			if rows != c.rows || cols != c.cols {
				t.Errorf("batchSize = %dx%d, want %dx%d", rows, cols, c.rows, c.cols)
			}
		})
	}
}

// TestRun_exBatchScreenSize: a batch session takes its size from COLUMNS and
// LINES, and the options follow nvi's opts_init (D305): print output wraps
// at COLUMNS, scroll is (lines - 1) / 2 and window lines - 1.
func TestRun_exBatchScreenSize(t *testing.T) {
	t.Setenv("TERM", "xterm")
	t.Setenv("COLUMNS", "20")
	t.Setenv("LINES", "10")
	file := writeFixture(t, "aaaa bbbb cccc dddd eeee ffff\n")
	code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", file}, false,
		"set lines? columns? scroll? window?\n1p\nq\n")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	want := []string{
		// nvi's :set lays out the values in columns that fit in 20.
		"columns=20", "lines=10", "scroll=4", "window=9",
		"aaaa bbbb cccc dddd ", "eeee ffff",
	}
	if got := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n"); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}
