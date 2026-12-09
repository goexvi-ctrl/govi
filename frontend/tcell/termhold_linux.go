//go:build linux

package tcell

import "golang.org/x/sys/unix"

// termiosGet and termiosSet read and set the modes of the terminal fd
// (TermHold); a set takes effect at once, dropping no input.
func termiosGet(fd int) (*unix.Termios, error) { return unix.IoctlGetTermios(fd, unix.TCGETS) }
func termiosSet(fd int, t *unix.Termios) error { return unix.IoctlSetTermios(fd, unix.TCSETS, t) }

// disableHoldKeys turns off the special keys nvi's vi turns off
// (viHoldTermios). Linux has no delayed suspend or status key.
func disableHoldKeys(t *unix.Termios) {
	const off = 0 // _POSIX_VDISABLE
	for _, k := range []int{unix.VQUIT, unix.VSUSP, unix.VLNEXT, unix.VDISCARD} {
		t.Cc[k] = off
	}
}
