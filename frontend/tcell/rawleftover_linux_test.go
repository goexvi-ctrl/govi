//go:build linux

package tcell

import (
	"os"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// D515: keys that reach a Linux terminal in raw mode and are still waiting
// when cooked mode comes back keep their raw CR; rawLeftover takes them as
// they came, and nothing else.
func TestRawLeftoverLinux(t *testing.T) {
	ptmx, tty, err := pty.Open()
	if err != nil {
		t.Skipf("no pty: %v", err)
	}
	defer ptmx.Close()
	defer tty.Close()

	if got := rawLeftover(tty); got != nil {
		t.Fatalf("nothing waiting: got %q", got)
	}

	saved, err := term.MakeRaw(int(tty.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ptmx.Write([]byte("vi\r")); err != nil {
		t.Fatal(err)
	}
	// Wait until the terminal has the three bytes.
	deadline := time.Now().Add(2 * time.Second)
	for {
		n, err := unix.IoctlGetInt(int(tty.Fd()), unix.TIOCINQ)
		if err == nil && n == 3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("FIONREAD = %d, %v; want 3", n, err)
		}
		time.Sleep(time.Millisecond)
	}
	if err := term.Restore(int(tty.Fd()), saved); err != nil {
		t.Fatal(err)
	}
	if got := rawLeftover(tty); string(got) != "vi\r" {
		t.Fatalf("rawLeftover = %q, want %q", got, "vi\r")
	}
	if got := rawLeftover(tty); got != nil {
		t.Fatalf("second call: got %q, want nothing", got)
	}

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	w.Write([]byte("x\r"))
	if got := rawLeftover(r); got != nil {
		t.Fatalf("pipe: got %q, want nil (not a terminal)", got)
	}
}
