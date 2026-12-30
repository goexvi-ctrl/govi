//go:build darwin || linux

package main

import (
	"strings"
	"testing"
)

// D355: Q right after the startup "Press Enter to continue" prompt, answered
// with Enter or ^C, writes nvi's newline after leaving vi (v_exmode), so the
// ex ":" prompt starts on a new bottom row and the prompt text scrolls up
// instead of being written over. After ^C, vi reports "Interrupted" as it
// leaves, on that new row.
func TestPtyStartupPromptThenQD355(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	prompt := "Press Enter to continue: "
	for _, answer := range []string{"\r", "\x03"} {
		s := startPtySession(t, "govi", "-c", "zzz", exFixture(t))
		s.waitOutput(func(o string) bool { return strings.HasSuffix(o, prompt) })
		s.send(answer)
		s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) })
		s.send("Q")
		s.waitOutput(func(o string) bool {
			i := strings.LastIndex(o, rmcup)
			return i >= 0 && strings.Contains(o[i:], exBottom+"\r\n") && strings.HasSuffix(o, ":")
		})
		s.send("q\n")
		s.waitExit()
	}
}

// D142, D323: with lines set at startup, the startup messages, the first
// screen and ex mode use that many rows of the terminal; ex mode that follows
// startup messages goes on below them.
func TestPtyStartupLinesOption(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	const row6, bottom = "\x1b[6;1H", "\x1b[24;1H"
	prompt := "Press Enter to continue: "
	s := startPtySession(t, "govi", "-c", "set lines=6|zzz", exFixture(t))
	s.waitOutput(func(o string) bool { return strings.HasSuffix(o, prompt) })
	if o := s.output(); !strings.HasPrefix(o, row6) || strings.Contains(o, bottom) {
		t.Errorf("startup message: %q, want it on row 6", o)
	}
	s.send("\r")
	s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) })
	s.send("Q")
	s.waitOutput(func(o string) bool {
		i := strings.LastIndex(o, rmcup)
		return i >= 0 && strings.Contains(o[i:], row6+"\r\n") && strings.HasSuffix(o, ":")
	})
	s.send("set lines?\nq\n")
	s.waitExit()
	if o := s.output(); !strings.Contains(o, "lines=6") {
		t.Errorf("lines after Q: %q", o)
	}

	s = startPtySession(t, "govi", "-e", "-c", "set lines=6|zzz", exFixture(t))
	s.waitOutput(func(o string) bool { return strings.HasSuffix(o, prompt) })
	s.send("\r")
	s.waitOutput(func(o string) bool { return strings.HasSuffix(o, "\n:") })
	s.send("q\n")
	s.waitExit()
	if n := strings.Count(s.output(), row6); n != 1 {
		t.Errorf("ex: moved to row 6 %d times, want once: %q", n, s.output())
	}
}
