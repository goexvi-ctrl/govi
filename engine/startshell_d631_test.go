package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestStartupShellOutputD631: what the startup commands have written is on the
// terminal before a shell command runs, so that the output is in order and
// nothing is lost, as in nvi, which writes everything at once. A lone command
// has nothing before it. :sh writes nvi's newline first.
func TestStartupShellOutputD631(t *testing.T) {
	for _, c := range []struct {
		exinit, cmd string
		term        string   // what the terminal got
		rest        []string // what is left for the host to write
	}{
		{"", "!echo hi", "hi\n", []string{"!"}},
		{"", "1p|!echo hi", "<startup>a\nhi\n", []string{"!"}},
		{"", "1p|!echo hi\n2p", "<startup>a\nhi\n", []string{"!", "b"}},
		{"zzz", "!echo hi", "<startup>EXINIT, 1: The zzz command is unknown\nhi\n", []string{"!"}},
		{"set ts?\n!echo ho", "!echo hi", "<startup>tabstop=8\nho\n<startup>!\nhi\n", []string{"!"}},
		{"", "1p|sh", "<startup>a\n<startup>\n", nil},
		{"", "1p|w !cat", "<startup>a\n", []string{"a", "b", "!"}},
		{"", "1p|1!cat", "<startup>a\n", []string{"!", "a"}},
	} {
		startupDir(t)
		t.Setenv("EXINIT", c.exinit)
		fe := &termStub{}
		e := New(fe, Options{})
		cleanupEngine(t, e)
		f := filepath.Join(t.TempDir(), "f")
		if err := os.WriteFile(f, []byte("a\nb\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := e.LoadStartup(); err != nil {
			t.Fatal(err)
		}
		if err := e.Open(f); err != nil {
			t.Fatal(err)
		}
		e.scr.opts.s["shell"] = "/bin/sh"
		e.RunStartupCmd(c.cmd, false)
		got := fe.tr.String()
		if strings.HasSuffix(c.cmd, "sh") { // then the shell's own prompt
			got = got[:min(len(got), len(c.term))]
		}
		if got != c.term {
			t.Errorf("%q, -c %q: terminal %q, want %q", c.exinit, c.cmd, got, c.term)
		}
		if got := e.TakeStartupOutput(); !reflect.DeepEqual(got, c.rest) {
			t.Errorf("%q, -c %q: left %q, want %q", c.exinit, c.cmd, got, c.rest)
		}
	}
}

// TestStartupShellInterruptD631: a ^C that ends a startup file's :! reports how
// the command ended and that the rest is discarded, but no "Interrupted": vi
// says that after its first command. The interrupt stops nothing else.
func TestStartupShellInterruptD631(t *testing.T) {
	const discard = "Ex command failed: pending commands discarded"
	killed := exec.Command("/bin/sh", "-c", "kill -INT $$").Run()
	for _, c := range []struct {
		exinit string
		want   []string
	}{
		{"!sleep 9", []string{"EXINIT, 1: sleep 9: received signal: Interrupt", "!"}},
		{"!sleep 9\nset nu", []string{"EXINIT, 1: sleep 9: received signal: Interrupt", "!", "EXINIT, 1: " + discard}},
		{"so s\nset nu", []string{"s, 1: sleep 9: received signal: Interrupt", "!", "s, 1: " + discard}},
	} {
		dir, _ := startupDir(t)
		if err := os.WriteFile(filepath.Join(dir, "s"), []byte("!sleep 9\nset nu\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("EXINIT", c.exinit)
		e := New(&termStub{interrupt: true, intrErr: killed}, Options{})
		cleanupEngine(t, e)
		if err := e.LoadStartup(); err != nil {
			t.Fatal(err)
		}
		if got := e.TakeStartupOutput(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: %q, want %q", c.exinit, got, c.want)
		}
		if intr, _ := e.TakeStartupInterrupt(); !intr || e.Interrupted() || e.scr.opts.Bool("number") {
			t.Errorf("%q: interrupt kept for vi %v, still set %v, number %v", c.exinit, intr, e.Interrupted(), e.scr.opts.Bool("number"))
		}
	}
}
