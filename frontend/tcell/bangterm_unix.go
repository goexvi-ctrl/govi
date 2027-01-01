//go:build unix

package tcell

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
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
	f.flashing().end()
	if err := f.scr.Suspend(); err != nil {
		return err
	}
	f.suspended, f.termLeft, f.aheadDone = true, true, false
	return nil
}

// TermReturn goes back to the full-screen display TermLeave or a vi read
// filter (TermRead) left. The screen is cleared, and the engine, told the size
// again, paints it whole. After a read filter the alternate screen was never
// left, so it is not entered again.
func (f *Frontend) TermReturn() {
	if !f.termLeft {
		return
	}
	held := f.readHeld
	f.termLeft, f.readHeld = false, false
	if f.closed {
		return
	}
	var err error
	if held {
		keepAltScreen(func() { err = f.scr.Resume() })
	} else {
		err = f.scr.Resume()
	}
	if err != nil {
		return
	}
	f.suspended = false
	f.forceSync = true
	w, h := f.scr.Size()
	f.eng.Resize(textRows(h), w)
}

// TermWrite writes s on the terminal.
func (f *Frontend) TermWrite(s string) {
	io.WriteString(f.term.out(), s)
	if s != "" {
		f.setTermOpen(!strings.HasSuffix(s, "\n"))
	}
}

// TermRun runs c with the terminal as its standard input, output and error.
// The terminal is in cooked mode with its signal keys on, so a ^C or ^\
// reaches the command and the editor both (the editor stays in the
// terminal's process group, as nvi does). The editor's own signal handling
// is set aside meanwhile: an interrupt is the command's, and is reported as
// interrupted, with how the command ended, not taken as the editor's next
// ^C; ^\ is dropped; the other signals are handled once the command is
// done. ^Z (SIGTSTP) is not caught, so it stops the editor along with the
// command, and the shell's fg resumes both.
func (f *Frontend) TermRun(c *exec.Cmd) (bool, error) {
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return f.runOnTerminal(c)
}

// TermRead runs a read filter (:r !cmd) with the terminal as its standard
// input, its output going where the caller has sent it (nvi ex/ex_filter.c
// FILTER_READ). In vi the full-screen display is set aside without leaving
// the alternate screen, as nvi's ex_read.c does for a filter read: the
// terminal goes back to the cooked mode the editor started in, with the
// cursor at the start of the bottom row (nvi cl_screen: "Move to the last
// line in the current screen"), so what is typed is echoed there. The
// display stays set aside until TermReturn, so that a message the command
// ends with can be written on the terminal, as nvi's vs_msg does while
// SC_SCR_EXWROTE is set (D329). In ex line mode, at the continue prompt of
// a :! run on the terminal, or in a session that never entered vi, the
// terminal is the editor's already.
func (f *Frontend) TermRead(c *exec.Cmd) (bool, error) {
	c.Stdin = os.Stdin
	if !f.inited || f.closed || f.suspended {
		return f.runOnTerminal(c)
	}
	_, h := f.scr.Size()
	var err error
	f.flashing().end()
	keepAltScreen(func() { err = f.scr.Suspend() })
	if err != nil {
		return false, err
	}
	f.suspended, f.termLeft, f.readHeld, f.aheadDone = true, true, true, false
	fmt.Fprintf(os.Stdout, "\x1b[%d;1H", h)
	return f.runOnTerminal(c)
}

// keepAltScreen runs fn, a tcell Suspend or Resume, so that it does not
// leave or enter the alternate screen, or clear it on the way out (tcell's
// TCELL_ALTSCREEN, which disengage and engage read each time). The variable
// is put back before fn's caller runs a command, so the command's
// environment does not have it.
func keepAltScreen(fn func()) {
	old, had := os.LookupEnv("TCELL_ALTSCREEN")
	os.Setenv("TCELL_ALTSCREEN", "disable")
	defer func() {
		if had {
			os.Setenv("TCELL_ALTSCREEN", old)
		} else {
			os.Unsetenv("TCELL_ALTSCREEN")
		}
	}()
	fn()
}

// runOnTerminal runs c, whose streams are set, while the terminal is in
// cooked mode with its signal keys on, so a ^C or ^\ reaches the command and
// the editor both (TermRun).
func (f *Frontend) runOnTerminal(c *exec.Cmd) (bool, error) {
	sigs := make(chan os.Signal, 16)
	signal.Notify(sigs, engine.CatchableSignals...)
	if f.sigCh != nil {
		signal.Stop(f.sigCh)
	}
	takeBack := keepForeground(os.Stdin)
	err := c.Run()
	takeBack()
	f.setTermOpen(false)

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
		f.setTermOpen(true) // the terminal's "^C"
		// With how the command ended, for ex's message (D458).
		return true, err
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
	f.setTermOpen(true)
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
	f.setTermOpen(true)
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
