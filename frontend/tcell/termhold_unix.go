//go:build unix

package tcell

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"

	"govi/engine"
)

// TermHold stops reading the terminal while a command run through pipes (a
// filter, :w !cmd, a shell file-name expansion) may read it itself, as nvi
// does by not reading it until the command is done (engine.TermHolder, D459):
// `:w !sudo tee %` reads a password from /dev/tty. The terminal is left in
// the mode nvi's vi has (viHoldTermios): no echo, a key at a time, the ^C
// key a SIGINT to the command and the editor both, which goes to the engine
// as the interrupt (InterruptSignal). The display stays on the alternate
// screen, with the cursor at the start of the bottom row, where nvi's is
// after the colon line; what the command writes on the terminal stays there
// until the screen is painted again.
//
// release puts the terminal back in the cooked mode it had and has tcell
// read it again (and set it raw), so the keys typed after the command ended
// are read then. Signals other than SIGINT that came meanwhile are handled
// after it. With no terminal of its own (a test's screen) nothing is held.
func (f *Frontend) TermHold() (*os.File, func()) {
	nothing := func() {}
	if !f.realTTY || !f.inited || f.closed || f.suspended {
		return nil, nothing
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, nothing
	}
	_, h := f.scr.Size()
	currentFlash.end()
	keepAltScreen(func() { err = f.scr.Suspend() })
	if err != nil {
		tty.Close()
		return nil, nothing
	}
	f.suspended = true
	fd := int(tty.Fd())
	cooked, err := termiosGet(fd)
	if err == nil {
		_ = termiosSet(fd, viHoldTermios(cooked))
	} else {
		cooked = nil
	}
	fmt.Fprintf(tty, "\x1b[%d;1H", h)
	stop := f.takeHeldSignals()
	return tty, func() {
		later := stop()
		if cooked != nil {
			_ = termiosSet(fd, cooked)
		}
		tty.Close()
		if !f.closed {
			keepAltScreen(func() { err = f.scr.Resume() })
			if err == nil {
				// tcell starts over with an empty cell buffer: the
				// next paint draws every cell, over what the command
				// wrote.
				f.suspended = false
			}
		}
		for _, s := range later {
			select {
			case f.sigCh <- s:
			default:
			}
		}
	}
}

// takeHeldSignals takes the editor's signals while the main loop is blocked
// in a command holding the terminal (TermHold): a SIGINT, the terminal's ^C,
// is the engine's interrupt at once; the others are kept, and stop returns
// them for the main loop.
func (f *Frontend) takeHeldSignals() (stop func() []os.Signal) {
	if f.sigIn == nil || f.eng == nil {
		return func() []os.Signal { return nil }
	}
	var later []os.Signal
	take := func(s os.Signal) {
		if engine.SignalInfoFor(s).Action == engine.SigActInterrupt {
			f.eng.InterruptSignal()
		} else {
			later = append(later, s)
		}
	}
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer restoreOnPanic()
		defer close(finished)
		for {
			select {
			case s := <-f.sigIn:
				take(s)
			case <-done:
				for {
					select {
					case s := <-f.sigIn:
						take(s)
					default:
						return
					}
				}
			}
		}
	}()
	return func() []os.Signal {
		close(done)
		<-finished
		return later
	}
}

// viHoldTermios is the terminal mode nvi's vi runs a filter in, its own
// (cl/cl_screen.c cl_vi_init): curses' raw mode and nonl -- no canonical
// input, no echo, no carriage return mapping, 8-bit characters, a read
// returns each key -- with output processing kept but no newline mapping,
// flow control as it was, and the signal keys on, but only the interrupt
// key: quit, suspend, delayed suspend, literal next, discard and status are
// off.
func viHoldTermios(cooked *unix.Termios) *unix.Termios {
	t := *cooked
	t.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.PARMRK | unix.ISTRIP |
		unix.INLCR | unix.IGNCR | unix.ICRNL
	t.Oflag |= unix.OPOST
	t.Oflag &^= unix.ONLCR
	t.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.IEXTEN | unix.PENDIN
	t.Lflag |= unix.ISIG
	t.Cflag &^= unix.CSIZE | unix.PARENB
	t.Cflag |= unix.CS8
	t.Cc[unix.VMIN] = 1
	t.Cc[unix.VTIME] = 0
	disableHoldKeys(&t)
	return &t
}
