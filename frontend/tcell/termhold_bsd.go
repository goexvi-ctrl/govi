//go:build darwin || dragonfly || freebsd || netbsd || openbsd

package tcell

import "golang.org/x/sys/unix"

// termiosGet and termiosSet read and set the modes of the terminal fd
// (TermHold); a set takes effect at once, dropping no input.
func termiosGet(fd int) (*unix.Termios, error) { return unix.IoctlGetTermios(fd, unix.TIOCGETA) }
func termiosSet(fd int, t *unix.Termios) error { return unix.IoctlSetTermios(fd, unix.TIOCSETA, t) }

// disableHoldKeys turns off the special keys nvi's vi turns off
// (viHoldTermios).
func disableHoldKeys(t *unix.Termios) {
	const off = 0xff // _POSIX_VDISABLE
	for _, k := range []int{unix.VQUIT, unix.VSUSP, unix.VDSUSP, unix.VLNEXT, unix.VDISCARD, unix.VSTATUS} {
		t.Cc[k] = off
	}
}
