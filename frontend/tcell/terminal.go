package tcell

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"syscall"
	"time"

	tc "github.com/gdamore/tcell/v2"

	"govi/engine"
)

// ErrInterrupted is what a Read of Terminal.In returns when a ^C ends it.
var ErrInterrupted = errors.New("interrupted")

// A Terminal is one that a program with the editor inside it has for it: a pane
// of the program's own, where several editors may run at once. The editor then
// leaves the standard streams, signals and environment of the process alone,
// and does not end it.
//
// Methods with a nil receiver are about the terminal of the process, which is
// what a Frontend from New has.
type Terminal struct {
	// Tty is the terminal in raw mode, from Start to Stop: the full screen.
	// If it has a method Unread([]byte), that is given what was typed behind
	// the command that ended the editor, before Stop, for whoever reads the
	// terminal next. When nobody is left at the terminal Read has to fail.
	Tty tc.Tty
	// In and Out are the terminal the rest of the time, in the cooked mode
	// of a tty: In gives lines, echoed, and io.EOF for a ^D; a newline
	// written to Out also returns to the first column. A ^C is
	// Signal(syscall.SIGINT), and after that the end of a waiting Read, with
	// ErrInterrupted. What was typed of the line is dropped.
	In  io.Reader
	Out io.Writer

	// LookupEnv is the environment; TERM has to be in it.
	LookupEnv func(name string) (string, bool)
	// Shell runs an interactive shell in the directory dir on In and Out,
	// for :sh. nil if there is none.
	Shell func(dir string) error

	signals chan os.Signal
}

// NewTerminal returns a Terminal without a Shell.
func NewTerminal(tty tc.Tty, in io.Reader, out io.Writer, lookupEnv func(string) (string, bool)) *Terminal {
	return &Terminal{Tty: tty, In: in, Out: out, LookupEnv: lookupEnv, signals: make(chan os.Signal, 8)}
}

// Signal is a signal for the editor on t, which never waits: SIGINT for a ^C in
// cooked mode, and SIGHUP when the terminal goes away. The changes are then
// kept in a recovery file, and the editor ends.
func (t *Terminal) Signal(s os.Signal) {
	select {
	case t.signals <- s:
	default:
	}
}

// Forward passes signals on to e until stop is called, while no Frontend runs
// that would: during the startup, and in a batch script. A ^C stops what e is
// doing. Others also do that, and are kept for the Frontend.
func (t *Terminal) Forward(e *engine.Engine) (stop func()) {
	done, finished := make(chan struct{}), make(chan struct{})
	var kept []os.Signal
	go func() {
		defer close(finished)
		for {
			select {
			case s := <-t.signals:
				if engine.SignalInfoFor(s).Action == engine.SigActInterrupt {
					e.Interrupt()
				} else {
					e.Terminate()
					kept = append(kept, s)
				}
			case <-done:
				return
			}
		}
	}()
	return sync.OnceFunc(func() {
		close(done)
		<-finished
		e.ClearInterrupt()
		for _, s := range kept {
			t.Signal(s)
		}
	})
}

// NewOn is New for the terminal t. The editor must have an
// engine.CommandRunner: a command cannot be given this terminal.
func NewOn(t *Terminal) (*Frontend, error) {
	ti, err := tc.LookupTerminfo(t.getenv("TERM"))
	if err != nil {
		return nil, err
	}
	own := *ti // tcell writes in it, and other screens have the same one
	raw := &rawTty{tty: t.Tty}
	raw.rec.lastV = -1
	scr, err := tc.NewTerminfoScreenFromTtyTerminfo(raw, &own)
	if err != nil {
		return nil, err
	}
	return &Frontend{scr: scr, term: t, raw: raw, quote: &quoteTracker{rec: &raw.rec}}, nil
}

func (t *Terminal) in() io.Reader {
	if t == nil {
		return os.Stdin
	}
	return t.In
}

func (t *Terminal) out() io.Writer {
	if t == nil {
		return os.Stdout
	}
	return t.Out
}

func (t *Terminal) errOut() io.Writer {
	if t == nil {
		return os.Stderr
	}
	return t.Out
}

func (t *Terminal) getenv(name string) string {
	if t == nil {
		return os.Getenv(name)
	}
	v, _ := t.LookupEnv(name)
	return v
}

// isTTY reports whether in and out are a terminal.
func (t *Terminal) isTTY() bool { return t != nil || exScreenTTY() }

// Size is the size of the terminal, 80 by 24 if it is not known.
func (t *Terminal) Size() (w, h int) {
	if t == nil {
		return termSize()
	}
	if s, err := t.Tty.WindowSize(); err == nil && s.Width > 0 && s.Height > 0 {
		return s.Width, s.Height
	}
	return 80, 24
}

// standout is standoutCodes for t.
func (t *Terminal) standout() (on, off string) {
	if t == nil {
		return standoutCodes()
	}
	ti, err := tc.LookupTerminfo(t.getenv("TERM"))
	if err != nil || ti.Reverse == "" || ti.AttrOff == "" {
		return "", ""
	}
	return ti.Reverse, ti.AttrOff
}

// startupWait is the package's startupWait for a t that is not nil. A Read
// that is left waiting when a signal ends the editor ends with the terminal.
func (t *Terminal) startupWait(sigCh <-chan os.Signal, handleSignal func(os.Signal) bool) (intr, exit bool) {
	over := make(chan error, 1)
	go func() {
		var b [1]byte
		for {
			n, err := t.In.Read(b[:])
			switch {
			case err != nil || n == 0 || b[0] == '\n' || b[0] == '\r':
				over <- err
				return
			case b[0] < 0x80 || b[0] >= 0xc0: // once for a UTF-8 character
				io.WriteString(t.Out, "\a")
			}
		}
	}()
	for {
		select {
		case err := <-over:
			if !errors.Is(err, ErrInterrupted) {
				return false, false
			}
			t.dropInterrupt(sigCh)
			return true, false
		case s := <-sigCh:
			if engine.SignalInfoFor(s).Action == engine.SigActFatal && handleSignal(s) {
				return false, true
			}
		}
	}
}

// pairWait is how long to wait for the other half of a ^C in cooked mode, which
// is a signal and the end of a Read.
const pairWait = 100 * time.Millisecond

// dropInterrupt takes the signal of a ^C that has ended a Read. It was sent
// first, but may not be through relaySignals.
func (t *Terminal) dropInterrupt(sigCh <-chan os.Signal) {
	select {
	case s := <-sigCh:
		if s != syscall.SIGINT {
			t.Signal(s)
		}
	case <-time.After(pairWait):
	}
}

// unread gives back what was typed for whoever has the terminal next.
func (t *Terminal) unread(p []byte) {
	if t == nil || len(p) == 0 {
		return
	}
	if u, ok := t.Tty.(interface{ Unread([]byte) }); ok {
		u.Unread(p)
	}
}

// runHostShell is RunShell for a t that is not nil.
func (f *Frontend) runHostShell(dir string, inExMode bool) error {
	if f.term.Shell == nil {
		return errors.New("Shell not available")
	}
	if inExMode || !f.inited || f.closed || f.suspended {
		return f.term.Shell(dir)
	}
	f.flashing().end()
	if err := f.scr.Suspend(); err != nil {
		return err
	}
	f.suspended = true
	fmt.Fprintln(f.term.Out)
	err := f.term.Shell(dir)
	if rerr := f.scr.Resume(); rerr != nil {
		return rerr
	}
	f.suspended, f.forceSync = false, true
	w, h := f.scr.Size()
	f.eng.Resize(textRows(h), w)
	return err
}
