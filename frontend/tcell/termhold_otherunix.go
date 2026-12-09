//go:build unix && !(darwin || dragonfly || freebsd || netbsd || openbsd || linux)

package tcell

import (
	"errors"

	"golang.org/x/sys/unix"
)

// termiosGet fails here: TermHold leaves the terminal in the cooked mode
// tcell's Suspend restores.
func termiosGet(fd int) (*unix.Termios, error) {
	return nil, errors.New("termios not supported")
}
func termiosSet(fd int, t *unix.Termios) error { return errors.New("termios not supported") }
func disableHoldKeys(t *unix.Termios)          {}
