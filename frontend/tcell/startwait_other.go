//go:build !unix

package tcell

import (
	"io"
	"os"
)

// startupWait reads the reply to the startup prompt from in: up to a
// newline, with a bell for every other character (see the unix version).
// There are no signals to watch here.
func startupWait(in *os.File, bell io.Writer, sigCh <-chan os.Signal, handleSignal func(os.Signal) bool) (intr, exit bool) {
	var b [1]byte
	for {
		if n, err := in.Read(b[:]); err != nil || n == 0 {
			return false, false
		}
		switch c := b[0]; {
		case c == '\n' || c == '\r':
			return false, false
		case c >= 0x80 && c < 0xc0:
		default:
			bell.Write([]byte{'\a'})
		}
	}
}
