package main

import (
	"os"
	"strings"
	"testing"
)

// TestRun_batchStartupCmdFails: a -c command that fails in its parsing (an
// unknown command, a bad address) is reported with no "Press Enter to
// continue", and then the whole script runs; the exit status is the
// script's. One whose own function fails ends the session before the
// script is read, as in nvi (D320), with status 1 where nvi's is 0 (kept,
// user 2026-12-07).
func TestRun_batchStartupCmdFails(t *testing.T) {
	cases := []struct {
		name, cmd, script string
		code              int
		stdout            string
		file              string
	}{
		{"unknown", "zzz", "1p\n2p\nwq\n", 0,
			"-c option, 1: The zzz command is unknown\na\nb\n", "a\nb\n"},
		{"unknown-script-edits", "zzz", "1d\nwq\n", 0,
			"-c option, 1: The zzz command is unknown\n", "b\n"},
		{"unknown-script-fails", "zzz", "1p\nyyy\n2p\n", 1,
			"-c option, 1: The zzz command is unknown\na\nscript, 2: The yyy command is unknown\n", "a\nb\n"},
		{"bad-address", "5000", "1p\nq\n", 0,
			"-c option, 1: Illegal address: only 2 lines in the file\na\n", "a\nb\n"},
		{"discarded", "zzz|2p", "1p\nq\n", 0,
			"-c option, 1: The zzz command is unknown\n-c option, 1: Ex command failed: pending commands discarded\na\n", "a\nb\n"},
		{"after-output", "2p|zzz", "1p\nq\n", 0,
			"b\n-c option, 1: The zzz command is unknown\na\n", "a\nb\n"},
		{"global-body", "g/a/zzz", "1p\nq!\n", 0,
			"-c option, 1: The zzz command is unknown\n-c option, 1: Ex command failed: pending commands discarded\na\n", "a\nb\n"},
		{"vi-bar-unknown", "vi|zzz", "1p\nq\n", 0,
			"-c option, 1: The zzz command is unknown\na\n", "a\nb\n"},
		{"no-match-ends", "s/zzz/X/", "1d\nwq\n", 1,
			"-c option, 1: No match found\n", "a\nb\n"},
		{"bad-set-ends", "set foo", "1d\nwq\n", 1,
			"-c option, 1: set: no foo option: 'set all' gives all option values\n", "a\nb\n"},
		{"change-then-fail-ends", "1d|s/zzz/X/", "wq\n", 1,
			"-c option, 1: No match found\n", "a\nb\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			file := writeFixture(t, "a\nb\n")
			code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", "-c", c.cmd, file}, true, c.script)
			if code != c.code {
				t.Errorf("exit %d, want %d (stderr %q)", code, c.code, stderr)
			}
			if stdout != c.stdout {
				t.Errorf("stdout %q, want %q", stdout, c.stdout)
			}
			if stderr != "" {
				t.Errorf("stderr %q, want none", stderr)
			}
			if got, err := os.ReadFile(file); err != nil || string(got) != c.file {
				t.Errorf("file %q, %v; want %q", got, err, c.file)
			}
		})
	}
}

// D554: the warning for a directory is printed as the file is opened, before
// what -c prints, with no script place in front.
func TestRun_batchDirectory(t *testing.T) {
	d := t.TempDir()
	want := "Warning: " + d + " is not a regular file\n"
	for _, args := range [][]string{{"-s", d}, {"-s", "-c", "=", d}} {
		_, stdout, stderr := runBatchIO(t, "goex", args, true, "q\n")
		if !strings.HasPrefix(stdout, want) || strings.Count(stdout, "Warning") != 1 || stderr != "" {
			t.Errorf("%q: stdout %q, stderr %q, want %q first", args, stdout, stderr, want)
		}
	}
}

// D610: the warning for a name below a regular file is printed the same way,
// and the script goes on until its write fails.
func TestRun_batchNotDirectory(t *testing.T) {
	file := writeFixture(t, "a\n")
	code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", file + "/x"}, true, "f\nw\nq!\n")
	want := "Warning: " + file + " is not a directory\n"
	if code != 1 || !strings.HasPrefix(stdout, want) || !strings.HasSuffix(stdout, "Error: script, 2: "+file+" is not a directory\n") || stderr != "" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// TestRun_batchVisual: :visual in a script fails, as there is no terminal
// for vi. What the rest of its line prints, and the error, go to standard
// error, an error with "ex/vi: " in front, as nvi's message queue does at
// its exit. In a :global it fails with no message (D337).
func TestRun_batchVisual(t *testing.T) {
	const noTerm = "ex/vi: Vi's standard input and output must be a terminal\n"
	cases := []struct {
		name, script   string
		stdout, stderr string
	}{
		{"vi", "vi\n1p\n", "", noTerm},
		{"visual", "visual\n1p\n", "", noTerm},
		{"addressed", "2vi\n1p\n", "", noTerm},
		{"bar-print", "1p|vi|2p\n1p\n", "a\n", "b\n" + noTerm},
		{"bar-error", "vi|zzz\n1p\n", "", "ex/vi: script, 1: The zzz command is unknown\n"},
		{"bar-quit", "vi|q\n1p\n", "", noTerm},
		{"global", "g/a/vi\n1p\n", "", ""},
		{"global-print", "g/a/p|vi\n1p\n", "a\n", ""},
		{"second-line", "1p\nvi\n2p\n", "a\n", noTerm},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			file := writeFixture(t, "a\nb\n")
			code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", file}, true, c.script)
			if code != 1 {
				t.Errorf("exit %d, want 1", code)
			}
			if stdout != c.stdout {
				t.Errorf("stdout %q, want %q", stdout, c.stdout)
			}
			if stderr != c.stderr {
				t.Errorf("stderr %q, want %q", stderr, c.stderr)
			}
		})
	}
	// In a -c command it changes nothing: the script runs.
	file := writeFixture(t, "a\nb\n")
	code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", "-c", "vi|2p", file}, true, "1p\n")
	if code != 0 || stdout != "b\na\n" || stderr != "" {
		t.Errorf("-c vi|2p: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// TestRun_batchCtrlD: a ^D with only blanks before it ends a script line
// there: a newline is written, the ^D command scrolls, and the rest of the
// line is the next command, with the next line number. Any other ^D is
// dropped (nvi ex_txt) (D325).
func TestRun_batchCtrlD(t *testing.T) {
	cases := []struct {
		name, script, stdout string
		code                 int
	}{
		{"scroll", "1\n\x04\n.=\n", "a\n\nb\nc\nd\ne\nf\n6\n", 0},
		{"rest", "1\n\x04p\n.=\n", "a\n\nb\nc\nd\ne\ne\n5\n", 0},
		{"blanks", "1\n \t\x04.=\n", "a\n\nb\nc\nd\ne\n5\n", 0},
		{"twice", "1\n\x04\x04.=\n", "a\n\nb\nc\nd\ne\n\nf\ng\nh\ni\n9\n", 0},
		{"line-numbers", "1\n\x04\nzzz\n", "a\n\nb\nc\nd\ne\nf\nscript, 4: The zzz command is unknown\n", 1},
		{"mid-command", "1p\x04\n", "a\n", 0},
		{"subst", "1s/a/x\x04y/\n1p\n", "xy\n", 0},
		{"input-text", "1a\nx\x04y\n\x04\n.\n1,3p\n", "a\nxy\n\n", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("LINES", "10")
			file := writeFixture(t, "a\nb\nc\nd\ne\nf\ng\nh\ni\nj\nk\nl\n")
			code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", file}, true, c.script)
			if code != c.code {
				t.Errorf("exit %d, want %d (stderr %q)", code, c.code, stderr)
			}
			if stdout != c.stdout {
				t.Errorf("stdout %q, want %q", stdout, c.stdout)
			}
		})
	}
}

// TestRun_batchOptions: batch mode turns off autoprint, prompt, verbose
// and warn, so :set lists them; a script that sets autoprint gets it
// (D326).
func TestRun_batchOptions(t *testing.T) {
	t.Setenv("TERM", "xterm")
	file := writeFixture(t, "abc\ndef\n")
	code, stdout, _ := runBatchIO(t, "goex", []string{"-s", file}, true,
		"set\nset ap\n1s/a/A/\n2d\nq!\n")
	want := "noautoprint     noprompt        term=\"xterm\"    nowarn\nAbc\nAbc\n"
	if code != 0 || stdout != want {
		t.Errorf("exit %d, stdout %q, want %q", code, stdout, want)
	}
}

// TestRun_startupCmdCommaD317: a -c or +cmd argument is one command, kept
// whole, as nvi takes it: a comma in an address range or a pattern does not
// split it into two "-c" commands (D317). Two real -c options are still
// refused (TestRun_flagConflicts).
func TestRun_startupCmdCommaD317(t *testing.T) {
	cases := []struct {
		name   string
		args   []string
		stdout string
		file   string
	}{
		{"range", []string{"-c", "2,4d"}, "a\ne\n", "a\ne\n"},
		{"joined", []string{"-c2,3d"}, "a\nd\ne\n", "a\nd\ne\n"},
		{"plus", []string{"+2,4d"}, "a\ne\n", "a\ne\n"},
		{"pattern", []string{"-c", "%s/c/x,y/"}, "a\nb\nx,y\nd\ne\n", "a\nb\nx,y\nd\ne\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			file := writeFixture(t, "a\nb\nc\nd\ne\n")
			args := append(append([]string{"-s"}, c.args...), file)
			code, stdout, stderr := runBatchIO(t, "goex", args, true, "%p\nwq\n")
			if code != 0 || stderr != "" {
				t.Errorf("exit %d stderr %q, want 0 and none", code, stderr)
			}
			if stdout != c.stdout {
				t.Errorf("stdout %q, want %q", stdout, c.stdout)
			}
			if got, err := os.ReadFile(file); err != nil || string(got) != c.file {
				t.Errorf("file %q, %v; want %q", got, err, c.file)
			}
		})
	}
	code, _, stderr := runBatchIO(t, "goex", []string{"-s", "-c", "1,2p", "+3,4p", writeFixture(t, "a\n")}, true, "")
	if want := "goex: only one -c command may be specified.\n"; code != 1 || stderr != want {
		t.Errorf("-c 1,2p +3,4p: exit %d stderr %q, want 1 %q", code, stderr, want)
	}
}

// TestRun_batchContinuedLines: a script line that ends in a backslash takes in
// the next one, as nvi's ex_txt reads it; an error names the line its command
// starts on. A script that ends there does not run the command (D543).
func TestRun_batchContinuedLines(t *testing.T) {
	for _, c := range []struct {
		script       string
		code         int
		stdout, file string
	}{
		{"1s/a/X\\\nY/\ng/b/s/b/c/\\\ns/$/!/\nwq\n", 0, "", "X\nY\nc!\n"},
		{"1s/a/X\\\nY/\nbogus\nwq\n", 1, "script, 3: The bogus command is unknown\n", "a\nb\n"},
		{"1p\\\n2p\nwq\n", 1, "script, 1: Usage: [line [,line]] p[rint] [count] [#l]\n" +
			"script, 1: Ex command failed: pending commands discarded\n", "a\nb\n"},
		{"a\nx\\\n.\nwq\n", 0, "", "a\nb\nx\\\n"},
		{"1d|w\\\n", 1, "", "a\nb\n"},
	} {
		file := writeFixture(t, "a\nb\n")
		code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", file}, true, c.script)
		got, err := os.ReadFile(file)
		if code != c.code || stdout != c.stdout || stderr != "" || err != nil || string(got) != c.file {
			t.Errorf("%q: exit %d, stdout %q, stderr %q, file %q", c.script, code, stdout, stderr, got)
		}
	}
}

// TestRun_batchLispFlag is D556: with -l the script's output starts with
// lisp's "not implemented" message, also with -s, as in nvi. The script runs
// on, and a set lisp in it has its own message.
func TestRun_batchLispFlag(t *testing.T) {
	const msg = "The lisp option is not implemented\n"
	file := writeFixture(t, "a\nb\n")
	for _, c := range []struct {
		args         []string
		script, want string
	}{
		{[]string{"-l", file}, "set lisp? showmatch?\n1p\nq\n", msg + "lisp            showmatch\na\n"},
		{[]string{"-s", "-l", file}, "1p\nq\n", msg + "a\n"},
		{[]string{"-s", "-l", "-c", "2p", file}, "1p\nq\n", msg + "b\na\n"},
		{[]string{"-s", "-l", file}, "set nolisp\nq\n", msg + "script, 1: " + msg},
		{[]string{"-s", file}, "1p\nq\n", "a\n"},
	} {
		code, stdout, stderr := runBatchIO(t, "goex", c.args, true, c.script)
		if code != 0 || stdout != c.want || stderr != "" {
			t.Errorf("%q %q: %d, stdout %q, stderr %q, want %q", c.args, c.script, code, stdout, stderr, c.want)
		}
	}
}

// D183: a control character a message quotes is written as ^X; a line of
// output is written as it is. The lines are nvi's.
func TestRun_batchMessageControlChars(t *testing.T) {
	for _, c := range []struct{ script, stdout string }{
		{"set nu\r\n", "script, 1: set: no nu^M option: 'set all' gives all option values\n"},
		{"so no\x01\x1bfile\n", "Error: script, 1: no^A^[file: No such file or directory\n"},
		{"cd /no\x16\tne\n", "Error: script, 1: /no^Ine: No such file or directory\n"},
		{"1p\nset tags=x\x01y|set tags?\nq\n", "a\ntags=\"x\x01y\"\n"},
	} {
		_, stdout, stderr := runBatchIO(t, "goex", []string{"-s", writeFixture(t, "a\nb\n")}, true, c.script)
		if stdout != c.stdout || stderr != "" {
			t.Errorf("%q: stdout %q (stderr %q), want %q", c.script, stdout, stderr, c.stdout)
		}
	}
}
