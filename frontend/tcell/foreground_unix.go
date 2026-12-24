//go:build unix

package tcell

import (
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/sys/unix"
)

// keepForeground notes that the editor's process group has the terminal, and
// returns a function to call when a command that was given the terminal is
// done. An interactive shell makes its own process group the terminal's
// foreground one and gives it back when it exits; one that is killed does
// not, and the editor, now in the background, would be stopped by its next
// read of the terminal, or read nothing. The terminal is then taken back,
// with the modes it had, which the shell has not restored either.
func keepForeground(tty *os.File) (restore func()) {
	fd := int(tty.Fd())
	own := unix.Getpgrp()
	if pg, err := unix.IoctlGetInt(fd, unix.TIOCGPGRP); err != nil || pg != own {
		return func() {}
	}
	modes, merr := termiosGet(fd)
	return func() {
		if pg, err := unix.IoctlGetInt(fd, unix.TIOCGPGRP); err != nil || pg == own {
			return
		}
		// A background process that changes the terminal gets SIGTTOU,
		// unless it ignores it.
		signal.Ignore(syscall.SIGTTOU)
		defer signal.Reset(syscall.SIGTTOU)
		if unix.IoctlSetPointerInt(fd, unix.TIOCSPGRP, own) == nil && merr == nil {
			_ = termiosSet(fd, modes)
		}
	}
}
