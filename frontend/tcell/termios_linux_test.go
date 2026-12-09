//go:build linux

package tcell

import "golang.org/x/sys/unix"

const ioctlReadTermios = unix.TCGETS
