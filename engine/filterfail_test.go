package engine

import (
	"strings"
	"syscall"
	"testing"
)

// D301: a filter read or write whose utility fails fails the command, as
// nvi's ex_filter does (proc_wait returns 1): the output of :r !cmd is still
// read in, but the cursor does not move and there is no autoprint; :w !cmd
// shows its output but prints no closing "!". :r ! prints its "!" first,
// even in a -s script (ex_read.c does not test SC_EX_SILENT).
func TestExFilterFailure(t *testing.T) {
	cases := []struct {
		name    string
		batch   bool
		line    string
		out     string // the output lines, joined by "|"
		err     string // the command's error, "" for none
		text    string // the buffer after the command
		cursorL int64
	}{
		{"read-fail", false, "r !echo x; false", "!", "echo x; false: exited with status 1", "aaa\nx\nbbb", 1},
		{"read-fail-batch", true, "r !echo x; false", "!", "echo x; false: exited with status 1", "aaa\nx\nbbb", 1},
		{"read-signal", true, "r !kill -9 $$", "!", "kill -9 $$: received signal: Killed", "aaa\nbbb", 1},
		{"read-ok-batch", true, "r !echo x", "!", "", "aaa\nx\nbbb", 2},
		{"read-ok", false, "r !echo x", "!|x", "", "aaa\nx\nbbb", 2},
		{"write-fail", false, "w !cat; false", "aaa|bbb", "cat; false: exited with status 1", "aaa\nbbb", 1},
		{"write-fail-batch", true, "w !cat; exit 3", "aaa|bbb", "cat; exit 3: exited with status 3", "aaa\nbbb", 1},
		{"write-ok", false, "w !cat", "aaa|bbb|!", "", "aaa\nbbb", 1},
		{"write-ok-batch", true, "w !cat", "aaa|bbb", "", "aaa\nbbb", 1},
		// The ! command never fails (ex_bang): the message is output.
		{"bang-fail", false, "!false", "false: exited with status 1|!", "", "aaa\nbbb", 1},
		{"bang-signal", true, "!kill -TERM $$", "kill -TERM $$: received signal: Terminated", "", "aaa\nbbb", 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, _, _ := newTestEngine(t, "aaa\nbbb\n")
			e.EnterEx()
			e.TakeMessage()
			e.ExFeedLine("1")
			var out []string
			var err error
			if c.batch {
				e.SetBatchMode()
				out, err = e.ExBatchLine(c.line)
			} else {
				out = e.ExFeedLine(c.line)
				// Interactive ex prints the error after the output.
				if c.err != "" {
					if n := len(out); n == 0 || out[n-1] != c.err {
						t.Fatalf("output %q, want it to end with %q", out, c.err)
					}
					out = out[:len(out)-1]
				}
			}
			if got := strings.Join(out, "|"); got != c.out {
				t.Errorf("output %q, want %q", got, c.out)
			}
			if c.batch {
				got := ""
				if err != nil {
					got = err.Error()
				}
				if got != c.err {
					t.Errorf("error %q, want %q", got, c.err)
				}
			}
			if got := bufText(e); got != c.text {
				t.Errorf("buffer %q, want %q", got, c.text)
			}
			if e.scr.cursor.Line != c.cursorL {
				t.Errorf("cursor line %d, want %d", e.scr.cursor.Line, c.cursorL)
			}
		})
	}
}

// The signal descriptions are nvi's sigmsg (ex/ex_shell.c).
func TestSigMsg(t *testing.T) {
	for sig, want := range map[syscall.Signal]string{
		syscall.SIGKILL:    "Killed",
		syscall.SIGSEGV:    "Segmentation fault",
		syscall.SIGABRT:    "Abort trap",
		syscall.SIGPIPE:    "Broken pipe",
		syscall.Signal(99): "Unknown signal: 99",
	} {
		if got := sigMsg(sig); got != want {
			t.Errorf("sigMsg(%d) = %q, want %q", sig, got, want)
		}
	}
}
