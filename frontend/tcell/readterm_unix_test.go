//go:build unix

package tcell

import (
	"bytes"
	"os"
	"os/exec"
	"testing"

	tc "github.com/gdamore/tcell/v2"
)

// keepAltScreen sets TCELL_ALTSCREEN=disable only while tcell's Suspend or
// Resume runs, and puts back what was there, so the read filter's command
// does not inherit it (D318).
func TestKeepAltScreen(t *testing.T) {
	for _, before := range []*string{nil, ptr("enable")} {
		if before == nil {
			os.Unsetenv("TCELL_ALTSCREEN")
		} else {
			t.Setenv("TCELL_ALTSCREEN", *before)
		}
		during := ""
		keepAltScreen(func() { during = os.Getenv("TCELL_ALTSCREEN") })
		if during != "disable" {
			t.Fatalf("during: %q", during)
		}
		v, ok := os.LookupEnv("TCELL_ALTSCREEN")
		if before == nil && ok || before != nil && v != *before {
			t.Fatalf("after: %q %v, want %v", v, ok, before)
		}
	}
}

func ptr(s string) *string { return &s }

// In ex line mode, or with the display already left, TermRead runs the
// command as it is, without touching the screen: its output goes where the
// caller sent it.
func TestTermReadSuspended(t *testing.T) {
	f := &Frontend{inited: true, suspended: true}
	c := exec.Command("/bin/sh", "-c", "echo out; echo err >&2")
	var buf bytes.Buffer
	c.Stdout, c.Stderr = &buf, &buf
	interrupted, err := f.TermRead(c)
	if interrupted || err != nil || buf.String() != "out\nerr\n" {
		t.Fatalf("interrupted %v err %v output %q", interrupted, err, buf.String())
	}
	if c.Stdin != os.Stdin {
		t.Fatal("the command's input is not the terminal")
	}
}

// In vi TermRead sets the display aside and leaves it so: the engine writes a
// message the command ended with on the terminal, or not, and then gives the
// display back with TermReturn (D329).
func TestTermReadHeld(t *testing.T) {
	sim := tc.NewSimulationScreen("")
	fe, err := NewWithScreen(sim)
	if err != nil {
		t.Fatal(err)
	}
	sim.SetSize(40, 10)
	fe.Attach(newTestEngine(t, fe))
	fe.inited = true
	c := exec.Command("/bin/sh", "-c", "echo out")
	var buf bytes.Buffer
	c.Stdout, c.Stderr = &buf, &buf
	if interrupted, err := fe.TermRead(c); interrupted || err != nil || buf.String() != "out\n" {
		t.Fatalf("interrupted %v err %v output %q", interrupted, err, buf.String())
	}
	if !fe.suspended || !fe.termLeft || !fe.readHeld {
		t.Fatalf("after TermRead: suspended %v termLeft %v readHeld %v", fe.suspended, fe.termLeft, fe.readHeld)
	}
	fe.TermReturn()
	if fe.suspended || fe.termLeft || fe.readHeld {
		t.Fatalf("after TermReturn: suspended %v termLeft %v readHeld %v", fe.suspended, fe.termLeft, fe.readHeld)
	}
}
