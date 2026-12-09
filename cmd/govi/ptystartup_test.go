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
