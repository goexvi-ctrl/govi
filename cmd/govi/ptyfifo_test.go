//go:build darwin || linux

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A FIFO does not freeze govi (S7 of the 2026-12-24 stress test): opening one
// or sourcing it does not wait for a writer, and a ^C or a fatal signal ends
// the wait of :r and :w.
func TestPtyFIFO(t *testing.T) {
	start := func(t *testing.T) (*ptySession, string, string) {
		s, path := startOnFixture(t)
		fifo := filepath.Join(filepath.Dir(path), "fifo")
		if err := syscall.Mkfifo(fifo, 0o600); err != nil {
			t.Fatal(err)
		}
		return s, path, fifo
	}
	alive := func(t *testing.T, s *ptySession, path string) {
		t.Helper()
		out := path + ".out"
		s.send(":w! " + out + "\r")
		waitFile(t, out, "alpha\nbeta\n")
		s.send(":q!\r")
		s.waitExit()
		s.assertCooked()
	}
	t.Run("so", func(t *testing.T) {
		s, path, fifo := start(t)
		s.send(":so " + fifo + "\r")
		alive(t, s, path)
	})
	t.Run("e", func(t *testing.T) {
		s, _, fifo := start(t)
		out := fifo + ".out"
		s.send(":e " + fifo + "\r")
		time.Sleep(200 * time.Millisecond)
		s.send(" ") // for a continue prompt, if the warning takes two rows
		s.send("ix\x1b:w! " + out + "\r")
		waitFile(t, out, "x\n")
		s.send(":q!\r")
		s.waitExit()
	})
	for _, cmd := range []string{":r ", ":w! "} {
		for _, held := range []bool{false, true} {
			if held && cmd == ":w! " {
				continue // two short lines fit in the FIFO
			}
			name := cmd[1:2]
			if held {
				name += " other end idle"
			}
			t.Run(name, func(t *testing.T) {
				for _, sig := range []syscall.Signal{0, syscall.SIGHUP, syscall.SIGTERM} {
					s, path, fifo := start(t)
					if held {
						// Both ends open, nothing read or written.
						f, err := os.OpenFile(fifo, os.O_RDWR, 0)
						if err != nil {
							t.Fatal(err)
						}
						defer f.Close()
					}
					s.send(cmd + fifo + "\r")
					time.Sleep(300 * time.Millisecond)
					if sig == 0 {
						s.send("\x03")
						time.Sleep(200 * time.Millisecond)
						alive(t, s, path)
						continue
					}
					if err := s.cmd.Process.Signal(sig); err != nil {
						t.Fatal(err)
					}
					s.waitExit()
					s.assertCooked()
				}
			})
		}
	}
	t.Run("r reads it all", func(t *testing.T) {
		s, path, fifo := start(t)
		s.send(":r " + fifo + "\r")
		f, err := os.OpenFile(fifo, os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		f.WriteString("one\n")
		time.Sleep(100 * time.Millisecond)
		f.WriteString("two\n")
		f.Close()
		time.Sleep(200 * time.Millisecond)
		s.send(":w\r")
		waitFile(t, path, "alpha\none\ntwo\nbeta\n")
		// The space ends the wait: the messages took more than one row.
		s.send(" :q\r")
		s.waitExit()
	})
}

// A shell started with :sh that is killed does not give the terminal back;
// govi takes it. It used to stay in the background, deaf to every key.
func TestPtyKilledShell(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	s, path := startOnFixture(t)
	s.send(":sh\r")
	time.Sleep(700 * time.Millisecond)
	s.send("kill -9 $$\r")
	time.Sleep(700 * time.Millisecond)
	s.send("ix\x1b:w\r")
	waitFile(t, path, "xalpha\nbeta\n")
	s.send(":q\r")
	s.waitExit()
	s.assertCooked()
}
