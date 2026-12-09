//go:build unix

package tcell

import (
	"bytes"
	"io"
	"os"
	"syscall"
	"testing"
	"time"
)

// D343: at the startup "Press Enter to continue: " every character but a
// newline rings the bell, as nvi's wait loop does (common/main.c: scr_bell
// for each E_CHARACTER that is not K_CR or K_NL); the wait ends at the
// newline and leaves what follows it unread. D342: a ^C (SIGINT) ends the
// wait too, and a fatal signal ends the editor.
func TestStartupWait(t *testing.T) {
	never := func(os.Signal) bool { t.Error("handleSignal called"); return false }
	cases := []struct {
		name, in string
		bells    int
	}{
		{"enter", "\n", 0},
		{"carriage return", "\r", 0},
		{"three", "abc\n", 3},
		{"escape", "\x1b\n", 1},
		{"tab and control", "a\tb\x01\n", 4},
		{"utf-8", "\xc3\xa9\n", 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			w.WriteString(c.in + "rest")
			w.Close()
			var bell bytes.Buffer
			intr, exit := startupWait(r, &bell, make(chan os.Signal, 1), never)
			if intr || exit {
				t.Errorf("intr %v exit %v", intr, exit)
			}
			if got := bytes.Count(bell.Bytes(), []byte{'\a'}); got != c.bells || bell.Len() != got {
				t.Errorf("bells %q, want %d", bell.String(), c.bells)
			}
			if rest, _ := io.ReadAll(r); string(rest) != "rest" {
				t.Errorf("left %q, want the typeahead", rest)
			}
		})
	}

	t.Run("interrupt", func(t *testing.T) {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		defer w.Close()
		sigCh := make(chan os.Signal, 1)
		go func() {
			time.Sleep(20 * time.Millisecond)
			sigCh <- syscall.SIGWINCH // not for the wait: it goes on
			sigCh <- syscall.SIGINT
		}()
		var bell bytes.Buffer
		intr, exit := startupWait(r, &bell, sigCh, never)
		if !intr || exit || bell.Len() != 0 {
			t.Errorf("intr %v exit %v bells %q", intr, exit, bell.String())
		}
	})

	t.Run("fatal", func(t *testing.T) {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		defer w.Close()
		sigCh := make(chan os.Signal, 1)
		sigCh <- syscall.SIGTERM
		var got os.Signal
		intr, exit := startupWait(r, io.Discard, sigCh, func(s os.Signal) bool { got = s; return true })
		if intr || !exit || got != syscall.SIGTERM {
			t.Errorf("intr %v exit %v signal %v", intr, exit, got)
		}
	})
}
