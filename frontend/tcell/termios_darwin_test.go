//go:build darwin

package tcell

import "golang.org/x/sys/unix"

const ioctlReadTermios = unix.TIOCGETA
