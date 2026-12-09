//go:build darwin || linux

package main

import (
	"strings"
	"testing"
)

// TestPtyExSubstConfirm (D383): in ex mode on a terminal a :s///c prints
// the line with the match and a ^ line under it ending in "[ynq]", and
// reads the answer on that line. A ^D at the start of the answer is
// dropped (nvi ex_txt), so "^Dy" is yes; ^C is q: "Interrupted", and the
// ":" prompt is back.
func TestPtyExSubstConfirm(t *testing.T) {
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	s := startPtySession(t, "govi", "-e", exFixture(t))
	s.waitOutput(func(o string) bool { return strings.HasSuffix(o, ":") })
	s.send("%s/a/X/gc\n")
	s.waitOutput(func(o string) bool { return strings.HasSuffix(o, "alpha\r\n^[ynq]") })
	s.send("y\n")
	s.waitOutput(func(o string) bool { return strings.HasSuffix(o, "Xlpha\r\n    ^[ynq]") })
	s.send("\x04")
	s.send("y\n")
	s.waitOutput(func(o string) bool { return strings.HasSuffix(o, "beta\r\n   ^[ynq]") })
	s.send("\x03")
	s.waitOutput(func(o string) bool {
		i := strings.LastIndex(o, "^[ynq]^C\r\n")
		return i >= 0 && strings.Contains(o[i:], "Interrupted") && strings.HasSuffix(o, ":")
	})
	s.send("%p\n")
	s.waitOutput(func(o string) bool { return strings.HasSuffix(o, "XlphX\r\nbeta\r\n:") })
	s.send("q!\n")
	s.waitExit()
}
