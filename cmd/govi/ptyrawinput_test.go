//go:build darwin || linux

package main

import (
	"strings"
	"syscall"
	"testing"
	"time"
)

func startOnFixture(t *testing.T) (*ptySession, string) {
	t.Helper()
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	t.Setenv("LC_ALL", "en_US.UTF-8")
	path := exFixture(t)
	s := startPtySession(t, "govi", path)
	s.waitOutput(func(o string) bool { return strings.Contains(o, smcup) && strings.Contains(o, "f.txt") })
	return s, path
}

// A byte that is not UTF-8 goes into the text as it is, and govi goes on
// reading keys. It used to loop in tcell's input decoding for ever (S1 of the
// 2026-12-24 stress test).
func TestPtyInvalidUTF8Input(t *testing.T) {
	for _, c := range []struct{ name, keys, want string }{
		{"latin-1", "i\xe9.\x1b", "\xe9.alpha\nbeta\n"},
		{"cut short", "i\xc3a\x1b", "\xc3aalpha\nbeta\n"},
		{"command mode", "\x80ix\x1b", "xalpha\nbeta\n"},
		{"at the end of the insert", "i\xe9\x1b", "\xe9alpha\nbeta\n"},
		{"never valid", "i\xff\xfe\xc0\x1b", "\xff\xfe\xc0alpha\nbeta\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, path := startOnFixture(t)
			s.send(c.keys)
			time.Sleep(200 * time.Millisecond)
			s.send(":w\r")
			waitFile(t, path, c.want)
			s.send(":q\r")
			s.waitExit()
			s.assertCooked()
		})
	}
}

// A fatal signal ends govi after such a byte, and with more keys waiting than
// govi has read.
func TestPtyFatalSignalWithPendingInput(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGHUP, syscall.SIGTERM} {
		for _, keys := range []string{"i\xe9x", "i" + strings.Repeat("some text\r", 3000)} {
			s, _ := startOnFixture(t)
			s.send(keys)
			time.Sleep(100 * time.Millisecond)
			if err := s.cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			s.waitExit()
			s.assertCooked()
		}
	}
}

// Text right after an <Esc>, in one write, is not taken for a control
// sequence (S2 of the stress test, and D548). nvi gives the same files.
func TestPtyEscThenText(t *testing.T) {
	for _, c := range []struct{ keys, want string }{
		{"ihello<Esc>X", "heloalpha\nbeta\n"},
		{"ihello<Esc>]]", "helloalpha\nbeta\n"},
		{"ihello<Esc>^", "helloalpha\nbeta\n"},
		{"ihello<Esc>_", "helloalpha\nbeta\n"},
		{"ihello<Esc>N", "helloalpha\nbeta\n"},
		{"ihello<Esc>\\", "helloalpha\nbeta\n"},
		{"ihello<Esc>[2", "helloalpha\nbeta\n"},
		{"ihello<Esc>[[", "helloalpha\nbeta\n"},
		{"iab<Esc>Onew line<Esc>", "new line\nabalpha\nbeta\n"},
		{"iab<Esc>Othe line<Esc>", "the line\nabalpha\nbeta\n"},
		{"ia^V<Esc><Esc>:s/a/Q/\r", "Q\x1balpha\nbeta\n"},
		{"ia^V<Esc>^x<Esc>", "a\x1b^xalpha\nbeta\n"},
		{"ia<Esc><Esc><Esc>jib<Esc>", "aalpha\nbbeta\n"},
		{"ia<Esc>\tjib<Esc>", "aalpha\nbbeta\n"},
		// Real keys still work.
		{"ia<Esc>[Bb<Esc>", "aalpha\nbbeta\n"},
		{"ia<Esc>OBb<Esc>", "aalpha\nbbeta\n"},
		{"ia<Esc>[200~p\rq<Esc>[201~<Esc>", "ap\nqalpha\nbeta\n"},
	} {
		t.Run(c.keys, func(t *testing.T) {
			s, path := startOnFixture(t)
			s.send(strings.NewReplacer("<Esc>", "\x1b", "^V", "\x16").Replace(c.keys))
			time.Sleep(900 * time.Millisecond) // past every wait for a sequence
			s.send(":w!\r")
			waitFile(t, path, c.want)
			s.send(":q!\r")
			s.waitExit()
		})
	}
}
