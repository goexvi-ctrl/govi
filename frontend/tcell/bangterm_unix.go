//go:build unix

package tcell

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/term"

	"govi/engine"
)

// The terminal frontend gives the terminal to a :!cmd as nvi does
// (engine.TerminalRunner; nvi ex/ex_shell.c ex_exec_proc, vi/vs_msg.c
// vs_ex_resolve and vs_wait).

// TermLeave leaves the full-screen display for the terminal's normal screen,
// in the cooked mode the editor started in. In ex line mode (Q, or a session
// that never entered vi) the terminal is already the editor's.
func (f *Frontend) TermLeave() error {
	if !f.inited || f.closed || f.suspended {
		return nil
	}
	if err := f.scr.Suspend(); err != nil {
		return err
	}
	f.suspended, f.termLeft, f.aheadDone = true, true, false
	return nil
}

// TermReturn goes back to the full-screen display TermLeave left. The screen
// is cleared, and the engine, told the size again, paints it whole.
func (f *Frontend) TermReturn() {
	if !f.termLeft {
		return
	}
	f.termLeft = false
	if f.closed {
		return
	}
	if err := f.scr.Resume(); err != nil {
		return
	}
	f.suspended = false
	f.forceSync = true
	w, h := f.scr.Size()
	f.eng.Resize(textRows(h), w)
}

// TermWrite writes s on the terminal.
func (f *Frontend) TermWrite(s string) {
	os.Stdout.WriteString(s)
}

// TermRun runs c with the terminal as its standard input, output and error.
// The terminal is in cooked mode with its signal keys on, so a ^C or ^\
// reaches the command and the editor both (the editor stays in the
// terminal's process group, as nvi does). The editor's own signal handling
// is set aside meanwhile: an interrupt is the command's, and is reported as
// interrupted, not taken as the editor's next ^C; ^\ is dropped; the other
// signals are handled once the command is done. ^Z (SIGTSTP) is not caught,
// so it stops the editor along with the command, and the shell's fg resumes
// both.
func (f *Frontend) TermRun(c *exec.Cmd) (bool, error) {
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	sigs := make(chan os.Signal, 16)
	signal.Notify(sigs, engine.CatchableSignals...)
	if f.sigCh != nil {
		signal.Stop(f.sigCh)
	}
	err := c.Run()

	interrupted := false
	var later []os.Signal
	take := func(s os.Signal) {
		switch s {
		case syscall.SIGINT:
			interrupted = true
		case syscall.SIGQUIT:
		default:
			later = append(later, s)
		}
	}
	// A command killed by the interrupt: the editor's copy of the signal
	// may still be on its way; wait for it a little, so it does not reach
	// the editor's own handling afterward.
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if ws, ok := exitErr.Sys().(syscall.WaitStatus); ok && ws.Signaled() && ws.Signal() == syscall.SIGINT {
			select {
			case s := <-sigs:
				take(s)
			case <-time.After(100 * time.Millisecond):
			}
			interrupted = true
		}
	}
	if f.sigCh != nil {
		signal.Notify(f.sigCh, engine.CatchableSignals...)
	}
	signal.Stop(sigs)
	for drained := false; !drained; {
		select {
		case s := <-sigs:
			take(s)
		default:
			drained = true
		}
	}
	for _, s := range later {
		select {
		case f.sigCh <- s:
		default:
		}
	}
	if interrupted {
		return true, nil
	}
	return false, err
}

// TermKey writes the continue prompt where the cursor is, cut to the
// terminal's width as nvi's curses cuts it, and reads one key in raw mode:
// the next of the editor's queued keys, the keys read ahead, the terminal's
// (termInput).
func (f *Frontend) TermKey(prompt string, queued func() (rune, bool)) (rune, error) {
	if w, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil && w > 1 && len(prompt) >= w {
		// Then a backspace, as nvi's curses moves the cursor back from
		// past the end of the line it thinks it is writing.
		prompt = prompt[:w] + "\b"
	} else {
		prompt += "\x1b[K"
	}
	os.Stdout.WriteString(prompt)
	fd := int(os.Stdin.Fd())
	old, err := term.MakeRaw(fd)
	if err != nil {
		return 0, err
	}
	defer term.Restore(fd, old)
	in := &termInput{f: f, queued: queued, tty: os.Stdin}
	defer in.done()
	return readTermKey(in)
}

// TermLine writes ":" over the continue prompt's line and reads an ex
// command line in raw mode (readTermLine), from what TermKey reads.
func (f *Frontend) TermLine(queued func() (rune, bool)) (string, engine.TermLineEnd, error) {
	os.Stdout.WriteString("\r\x1b[K:")
	fd := int(os.Stdin.Fd())
	old, err := term.MakeRaw(fd)
	if err != nil {
		return "", engine.TermLineCancel, err
	}
	defer term.Restore(fd, old)
	in := &termInput{f: f, queued: queued, tty: os.Stdin}
	defer in.done()
	return readTermLine(in, os.Stdout)
}
