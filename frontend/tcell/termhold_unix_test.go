//go:build unix

package tcell

import (
	"os"
	"syscall"
	"testing"
	"time"

	tc "github.com/gdamore/tcell/v2"
	"golang.org/x/sys/unix"

	"govi/engine"
)

// D459: the mode a held terminal is left in is nvi's vi mode: no echo or
// canonical input, no CR mapping, the signal keys on with only the
// interrupt key, output processing without the newline mapping, flow
// control as it was.
func TestViHoldTermios(t *testing.T) {
	cooked := &unix.Termios{
		Iflag: unix.ICRNL | unix.IXON | unix.BRKINT,
		Oflag: unix.OPOST | unix.ONLCR,
		Lflag: unix.ECHO | unix.ICANON | unix.ISIG | unix.IEXTEN | unix.ECHOE,
		Cflag: unix.CS7 | unix.PARENB,
	}
	cooked.Cc[unix.VINTR] = 3
	cooked.Cc[unix.VQUIT] = 0x1c
	cooked.Cc[unix.VSUSP] = 0x1a
	cooked.Cc[unix.VERASE] = 0x7f
	got := viHoldTermios(cooked)
	if got.Lflag&(unix.ECHO|unix.ICANON|unix.IEXTEN) != 0 || got.Lflag&unix.ISIG == 0 {
		t.Errorf("lflag %#x: want -echo -icanon -iexten isig", got.Lflag)
	}
	if got.Iflag&(unix.ICRNL|unix.BRKINT) != 0 || got.Iflag&unix.IXON == 0 {
		t.Errorf("iflag %#x: want -icrnl -brkint ixon", got.Iflag)
	}
	if got.Oflag&unix.OPOST == 0 || got.Oflag&unix.ONLCR != 0 {
		t.Errorf("oflag %#x: want opost -onlcr", got.Oflag)
	}
	if got.Cflag&unix.CSIZE != unix.CS8 || got.Cflag&unix.PARENB != 0 {
		t.Errorf("cflag %#x: want cs8 -parenb", got.Cflag)
	}
	if got.Cc[unix.VMIN] != 1 || got.Cc[unix.VTIME] != 0 {
		t.Errorf("min %d time %d, want 1 and 0", got.Cc[unix.VMIN], got.Cc[unix.VTIME])
	}
	if got.Cc[unix.VINTR] != 3 || got.Cc[unix.VERASE] != 0x7f {
		t.Errorf("intr %#x erase %#x changed", got.Cc[unix.VINTR], got.Cc[unix.VERASE])
	}
	if got.Cc[unix.VQUIT] == 0x1c || got.Cc[unix.VSUSP] == 0x1a {
		t.Errorf("quit %#x susp %#x still on", got.Cc[unix.VQUIT], got.Cc[unix.VSUSP])
	}
	if cooked.Lflag&unix.ICANON == 0 {
		t.Error("the cooked modes were changed")
	}
}

// A screen that is not the frontend's own terminal is not held.
func TestTermHoldNoTerminal(t *testing.T) {
	fe, err := NewWithScreen(tc.NewSimulationScreen(""))
	if err != nil {
		t.Fatal(err)
	}
	defer fe.Close()
	tty, release := fe.TermHold()
	if tty != nil || fe.suspended {
		t.Fatalf("held: tty %v suspended %v", tty, fe.suspended)
	}
	release()
}

// While a command holds the terminal, the terminal's ^C is the engine's
// interrupt at once; the other signals wait for the main loop.
func TestTakeHeldSignals(t *testing.T) {
	eng := engine.New(&nullFrontend{}, engine.Options{})
	defer eng.Close()
	sigs := make(chan os.Signal, 4)
	f := &Frontend{eng: eng, sigIn: sigs}
	stop := f.takeHeldSignals()
	sigs <- syscall.SIGWINCH
	sigs <- syscall.SIGINT
	later := stop()
	if !eng.Interrupted() {
		t.Fatal("the SIGINT did not interrupt the engine")
	}
	if len(later) != 1 || later[0] != syscall.SIGWINCH {
		t.Fatalf("kept %v, want SIGWINCH", later)
	}
}

// A fatal signal is reported to the engine as it arrives, before the main
// loop takes it; the others are only passed on.
func TestRelaySignals(t *testing.T) {
	eng := engine.New(&nullFrontend{}, engine.Options{})
	defer eng.Close()
	f := &Frontend{eng: eng}
	in := make(chan os.Signal, 4)
	out, stop := f.relaySignals(in)
	defer stop()
	in <- syscall.SIGWINCH
	if s := <-out; s != syscall.SIGWINCH || eng.Interrupted() {
		t.Fatalf("got %v, interrupted %v", s, eng.Interrupted())
	}
	in <- syscall.SIGHUP
	for end := time.Now().Add(5 * time.Second); !eng.Interrupted(); {
		if time.Now().After(end) {
			t.Fatal("the SIGHUP did not stop the engine")
		}
		time.Sleep(time.Millisecond)
	}
	if s := <-out; s != syscall.SIGHUP {
		t.Fatalf("got %v, want SIGHUP", s)
	}
}

// nullFrontend is an engine host that shows nothing.
type nullFrontend struct{}

func (nullFrontend) Render(engine.View, engine.ChangeSet) {}
func (nullFrontend) Bell()                                {}
func (nullFrontend) SetTitle(string)                      {}
