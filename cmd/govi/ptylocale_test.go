//go:build darwin || linux

package main

import (
	"strings"
	"testing"
	"time"
)

// The text typed and shown is UTF-8 in every locale: in the C locale it used
// to be written as replacement characters, and govi did not start in one with
// a character set tcell does not know (S5 of the 2026-12-24 stress test).
func TestPtyLocales(t *testing.T) {
	for _, loc := range []string{"C", "POSIX", "en_US.UTF-8", "en_US.ISO8859-1", "de_DE.ISO8859-15@euro", "ja_JP.eucJP", "xx.nonsense"} {
		t.Run(loc, func(t *testing.T) {
			t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
			t.Setenv("LC_ALL", loc)
			path := exFixture(t)
			s := startPtySession(t, "govi", path)
			s.waitOutput(func(o string) bool { return strings.Contains(o, "f.txt") })
			s.send("iü日\xe9.\x1b")
			s.waitOutput(func(o string) bool { return strings.Contains(o, "ü") && strings.Contains(o, "日") })
			time.Sleep(100 * time.Millisecond)
			s.send(":w\r")
			waitFile(t, path, "ü日\xe9.alpha\nbeta\n")
			s.send(":q\r")
			s.waitExit()
			s.assertCooked()
		})
	}
}
