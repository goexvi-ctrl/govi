package conformance

import (
	"strings"
	"testing"
)

// TestBatchScreenSize (D305): with no terminal, both editors take the screen
// size from $TERM's terminfo entry (24x80 for xterm), overridden by LINES and
// COLUMNS (nvi cl_ssize); the options follow (scroll is (lines - 1) / 2,
// window lines - 1), and ex output wraps at COLUMNS. Standard error is a
// pipe here, so its window size plays no part.
func TestBatchScreenSize(t *testing.T) {
	oracle := FindOracle()
	if oracle == "" {
		t.Skip("no nvi oracle found")
	}
	govi, err := GoviBinary()
	if err != nil {
		t.Fatalf("GoviBinary: %v", err)
	}
	input := "short\nline two is a longer line with many words in it for wrapping tests ok\n" +
		"tab\there\n"
	cmds := []string{"set lines? columns? scroll? window?", "%p", "%l", "%nu", "1,2#", "="}
	envs := [][]string{
		{"TERM=xterm"},
		{"TERM=xterm", "COLUMNS=40"},
		{"TERM=xterm", "LINES=10"},
		{"TERM=xterm", "LINES=7", "COLUMNS=30"},
		{"TERM=xterm", "LINES=1", "COLUMNS=20"},
		{"TERM=xterm", "LINES=2"},
		{"TERM=xterm", "LINES=3", "COLUMNS=9"},
		{"TERM=xterm", "COLUMNS=25x"},
		{"TERM=vt52"},
		{"TERM=dumb"},    // no lines capability: 24
		{"TERM=sun"},     // 34x80, in tcell's built-in entries
		{"TERM=cons50"},  // 50x80, from the system terminfo database
		{"TERM=vt100-w"}, // 24x132, from the system terminfo database
		{"TERM=sun", "COLUMNS=50"},
	}
	for _, env := range envs {
		sess := ExSession{Input: input, Commands: cmds, Env: env}
		t.Run(strings.Join(env, ","), func(t *testing.T) {
			want := RunBatchBinaryFull(oracle, sess, 0)
			got := RunBatchBinaryFull(govi, sess, 0)
			if isInfraErr(want.ExitErr) || isInfraErr(got.ExitErr) {
				t.Fatalf("infra: nvi %v, govi %v", want.ExitErr, got.ExitErr)
			}
			if (want.ExitErr == nil) != (got.ExitErr == nil) {
				t.Errorf("exit: nvi %v, govi %v", want.ExitErr, got.ExitErr)
			}
			if got.Stdout != want.Stdout {
				t.Errorf("stdout:\n govi %q\n nvi  %q", got.Stdout, want.Stdout)
			}
		})
	}
}
