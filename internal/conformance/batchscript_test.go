package conformance

import (
	"strings"
	"testing"
)

// twenty is a 20-line file, a to t, longer than the 10-line screen the ^D
// cases use.
var twenty = strings.Join(strings.Split("abcdefghijklmnopqrst", ""), "\n") + "\n"

// batchScriptCases are batch sessions whose standard error and exit status
// are compared as well as their output and the file.
var batchScriptCases = []struct {
	name  string
	input string
	args  []string // before the file name
	env   []string
	cmds  []string
}{
	// D320: a -c command whose own function fails ends the session
	// before the script is read (nvi ex_cmd SC_EXIT_FORCE; nvi exits 0,
	// govi 1, see keptExit1). One
	// that fails in its parsing does not; nvi then asks "Press Enter to
	// continue" and govi does not, so those are cmd/govi tests.
	{"c-no-match", "abc\ndef\n", []string{"-c", "s/zzz/X/"}, nil, []string{"1d", "%p"}},
	{"c-bad-set", "abc\ndef\n", []string{"-c", "set foo"}, nil, []string{"1d", "%p"}},
	{"c-tagpop", "abc\ndef\n", []string{"-c", "tagpop"}, nil, []string{"1d", "%p"}},
	{"c-change-then-fail", "abc\ndef\n", []string{"-c", "1d|s/zzz/X/"}, nil, []string{"%p"}},
	{"c-global-body-no-match", "abc\ndef\n", []string{"-c", "g/a/s/zzz/X/"}, nil, []string{"%p"}},
	{"c-ok", "abc\ndef\n", []string{"-c", "1"}, nil, []string{"%p"}},
	// D337: :vi in a -c command changes nothing.
	{"c-vi", "abc\ndef\n", []string{"-c", "vi"}, nil, []string{"%p"}},
	{"c-vi-bar", "abc\ndef\n", []string{"-c", "vi|2p"}, nil, []string{"1p"}},

	// D326: batch mode turns off autoprint, prompt, verbose and warn.
	{"set-changed", "abc\n", nil, nil, []string{"set"}},
	{"set-query", "abc\n", nil, nil, []string{"set autoprint? prompt? verbose? warn?"}},
	{"set-verbose", "abc\n", nil, nil, []string{"set verbose", "set"}},
	{"set-autoprint", "abc\ndef\nghi\n", nil, nil, []string{"set autoprint", "1s/a/A/", "2d", "1"}},
	{"set-warn", "abc\n", nil, nil, []string{"set warn", "1d", "!true"}},

	// D337: :vi needs a terminal.
	{"vi", "abc\ndef\n", nil, nil, []string{"vi", "1p"}},
	{"visual", "abc\ndef\n", nil, nil, []string{"visual", "1p"}},
	{"vi-addr", "abc\ndef\n", nil, nil, []string{"2vi", "1p"}},
	{"vi-plus", "abc\ndef\n", nil, nil, []string{"vi +2", "1p"}},
	{"vi-bang", "abc\ndef\n", nil, nil, []string{"vi!", "1p"}},
	{"vi-file", "abc\ndef\n", nil, nil, []string{"vi f", "1p"}},
	{"vi-bar-print", "abc\ndef\nghi\n", nil, nil, []string{"1p|vi|2p", "3p"}},
	{"vi-bar-error", "abc\ndef\n", nil, nil, []string{"vi|1p|zzz", "2p"}},
	{"vi-bar-fail", "abc\ndef\n", nil, nil, []string{"vi|s/zzz/X/", "2p"}},
	{"vi-bar-info", "abc\ndef\n", nil, nil, []string{"vi|2p|tagpop", "1p"}},
	{"vi-bar-quit", "abc\ndef\n", nil, nil, []string{"vi|q", "1p"}},
	{"vi-global", "abc\ndef\n", nil, nil, []string{"g/a/vi", "2p"}},
	{"vi-global-print", "abc\nabd\n", nil, nil, []string{"g/a/p|vi", "2p"}},

	// D328: :unabbr of a word that is not an abbreviation fails.
	{"unabbr-none", "abc\n", nil, nil, []string{"unabbr x", "1p"}},
	{"unabbr-twice", "abc\ndef\n", nil, nil, []string{"ab x y", "unabbr x", "1p", "unabbr x", "2p"}},
	{"unabbr-usage", "abc\n", nil, nil, []string{"unabbr x y", "1p"}},
	{"unabbr-noarg", "abc\n", nil, nil, []string{"unabbr", "1p"}},
	{"unabbr-blanks", "abc\n", nil, nil, []string{"ab x y", "unabbr  x ", "1p"}},
	{"unabbr-global", "abc\n", nil, nil, []string{"g/a/unabbr x", "1p"}},

	// D325: a ^D at the start of a script line ends it there.
	{"ctrl-d", twenty, nil, []string{"LINES=10"}, []string{"1", "\x04", ".="}},
	{"ctrl-d-rest", twenty, nil, []string{"LINES=10"}, []string{"1", "\x04p", ".="}},
	{"ctrl-d-twice", twenty, nil, []string{"LINES=10"}, []string{"1", "\x04\x04", ".="}},
	{"ctrl-d-blanks", twenty, nil, []string{"LINES=10"}, []string{"1", " \t\x04 2p", ".="}},
	{"ctrl-d-line-numbers", twenty, nil, []string{"LINES=10"}, []string{"1", "\x04", "zzz"}},
	{"ctrl-d-rest-error", twenty, nil, []string{"LINES=10"}, []string{"1", "\x04zzz", "1p"}},
	{"ctrl-d-at-end", twenty, nil, []string{"LINES=10"}, []string{"19", "\x04", "1p"}},
	{"ctrl-d-last-line", twenty, nil, []string{"LINES=10"}, []string{"$", "\x04", "1p"}},
	{"ctrl-d-scroll-zero", twenty, nil, []string{"LINES=10"}, []string{"2", "set scroll=0", "\x04", ".=", "$", "\x04", ".="}},
	{"ctrl-d-append", twenty, nil, []string{"LINES=10"}, []string{"1", "\x04a", "new", ".", ".="}},
	{"ctrl-d-mid-command", twenty, nil, []string{"LINES=10"}, []string{"1p\x04", ".="}},
	{"ctrl-d-in-subst", "abc\n", nil, nil, []string{"1s/a/x\x04y/", "1p"}},
	{"ctrl-d-input-text", "abc\n", nil, nil, []string{"1a", "x\x04y", "\x04", ".", "%p"}},

	// D347: commands that change no line leave the buffer unmodified so q exits 0.
	{"noop-g-print-q", "hello\nworld\n", nil, nil, []string{"g/l/p", "q"}},
	{"noop-g-nomatch-d-q", "hello\nworld\n", nil, nil, []string{"g/zzz/d", "q"}},
	{"noop-v-print-q", "hello\nworld\n", nil, nil, []string{"v/./p", "q"}},
	{"noop-g-s-nomatch-q", "hello\nworld\n", nil, nil, []string{"g/o/s/zzz/y/", "q"}},
	{"noop-g-s-w-q", "hello\nworld\n", nil, nil, []string{"g/h/s/h/j/|w", "q"}},
	{"noop-11j-empty-q", "\nhello\n", nil, nil, []string{"1,1j", "q"}},
	{"noop-shift-l-unind-q", "hello\nworld\n", nil, nil, []string{"1<", "q"}},
	{"noop-shift-r-empty-q", "\nhello\n", nil, nil, []string{"1>", "q"}},
	{"noop-a-empty-q", "hello\nworld\n", nil, nil, []string{"a", ".", "q"}},
	{"noop-i-empty-q", "hello\nworld\n", nil, nil, []string{"i", ".", "q"}},
}

// keptExit1 names the cases where govi exits 1 and nvi 0: a -c command
// whose own function fails ends the session (D320); the exit status is a
// kept difference (user, 2026-12-07, D172).
var keptExit1 = map[string]bool{
	"c-no-match":         true,
	"c-bad-set":          true,
	"c-tagpop":           true,
	"c-change-then-fail": true,
}

// TestBatchScripts runs batchScriptCases through both binaries and compares
// exit status, file, stdout and stderr byte for byte.
func TestBatchScripts(t *testing.T) {
	oracle := FindOracle()
	if oracle == "" {
		t.Skip("no nvi oracle found")
	}
	govi, err := GoviBinary()
	if err != nil {
		t.Fatalf("GoviBinary: %v", err)
	}
	for _, tc := range batchScriptCases {
		t.Run(tc.name, func(t *testing.T) {
			sess := ExSession{Input: tc.input, Commands: tc.cmds, Args: tc.args, Env: tc.env}
			want := RunBatchBinaryFull(oracle, sess, 0)
			got := RunBatchBinaryFull(govi, sess, 0)
			if isInfraErr(want.ExitErr) {
				t.Fatalf("oracle infra: %v", want.ExitErr)
			}
			if isInfraErr(got.ExitErr) {
				t.Fatalf("govi infra: %v", got.ExitErr)
			}
			if keptExit1[tc.name] {
				// nvi exits 0 after a -c function failure; govi keeps
				// exit 1 (user, 2026-12-07; D172, D320).
				if want.ExitErr != nil || got.ExitErr == nil {
					t.Errorf("exit: nvi %v (want 0), govi %v (want 1)", want.ExitErr, got.ExitErr)
				}
			} else if (want.ExitErr == nil) != (got.ExitErr == nil) {
				t.Errorf("exit: nvi %v, govi %v", want.ExitErr, got.ExitErr)
			}
			if normalizeBuf(got.Content) != normalizeBuf(want.Content) {
				t.Errorf("file:\n govi %q\n nvi  %q", normalizeBuf(got.Content), normalizeBuf(want.Content))
			}
			if got.Stdout != want.Stdout {
				t.Errorf("stdout:\n govi %q\n nvi  %q", got.Stdout, want.Stdout)
			}
			if got.Stderr != want.Stderr {
				t.Errorf("stderr:\n govi %q\n nvi  %q", got.Stderr, want.Stderr)
			}
		})
	}
}
