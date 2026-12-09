//go:build unix

package tcell

import (
	"errors"
	"io"
	"os"
	"syscall"

	"golang.org/x/sys/unix"

	"govi/engine"
)

// startWaitPoll is how long one wait for input at the startup prompt lasts
// before the signal channel is looked at again.
const startWaitPollUsec = 50000

// startupWait reads the reply to the startup "Press Enter to continue: "
// from in, which the terminal delivers a line at a time (cooked mode), as
// nvi's main does (common/main.c, the SC_SCR_EX wait loop):
//
//   - a newline (or carriage return) ends the wait;
//   - every other character rings the bell (scr_bell, a plain \a on the ex
//     screen: cl_bell), and the wait goes on;
//   - an interrupt (SIGINT, the terminal's ^C) ends the wait too: intr is
//     true. The terminal has already thrown the rest of the line away.
//
// A fatal signal (SIGHUP, SIGTERM, ...) is handled at once with
// handleSignal, and exit reports that the editor is to stop. Other signals
// are left for later: the window size is read again when the screen starts.
//
// One byte is read at a time so that nothing past the newline is taken from
// in: what was typed ahead is for vi. A UTF-8 character rings the bell once.
func startupWait(in *os.File, bell io.Writer, sigCh <-chan os.Signal, handleSignal func(os.Signal) bool) (intr, exit bool) {
	fd := int(in.Fd())
	var b [1]byte
	for {
		select {
		case sig := <-sigCh:
			switch engine.SignalInfoFor(sig).Action {
			case engine.SigActInterrupt:
				return true, false
			case engine.SigActFatal:
				if handleSignal(sig) {
					return false, true
				}
			}
			continue
		default:
		}
		var rset unix.FdSet
		rset.Zero()
		rset.Set(fd)
		tv := unix.Timeval{Usec: startWaitPollUsec}
		n, err := unix.Select(fd+1, &rset, nil, nil, &tv)
		if err != nil {
			if errors.Is(err, syscall.EINTR) {
				continue
			}
			return false, false
		}
		if n == 0 {
			continue
		}
		if n, err := in.Read(b[:]); err != nil || n == 0 {
			return false, false
		}
		switch c := b[0]; {
		case c == '\n' || c == '\r':
			return false, false
		case c >= 0x80 && c < 0xc0:
			// The rest of a UTF-8 character: one bell for the whole.
		default:
			bell.Write([]byte{'\a'})
		}
	}
}
