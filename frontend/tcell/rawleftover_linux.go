//go:build linux

package tcell

import (
	"os"

	"golang.org/x/sys/unix"
)

// rawLeftover returns the bytes waiting in the terminal on f that arrived
// while it was in raw mode and that the screen's reader did not take before
// cooked mode came back (D515). Call it right after the screen is
// suspended.
//
// Linux keeps such bytes as they came: a CR stays a CR (no ICRNL) and is no
// line end for a cooked read, so `vi<CR>` typed a few milliseconds after
// ^\ (SIGQUIT) or Q would leave the first ex read waiting for a newline.
// The bytes are taken here instead and replayed as typed-ahead lines, which
// end at a CR or a NL (popAheadLine) and are echoed by govi, as the
// terminal did not echo them. The BSDs, macOS among them, reprocess
// pending input under the new modes (PENDIN) and need none of this.
//
// Only what FIONREAD counts at the switch is taken; a key typed after it is
// read by the cooked read as usual. It returns nil when f is not a
// terminal or nothing is waiting.
func rawLeftover(f *os.File) []byte {
	fd := int(f.Fd())
	if _, err := unix.IoctlGetTermios(fd, unix.TCGETS); err != nil {
		return nil // not a terminal
	}
	n, err := unix.IoctlGetInt(fd, unix.TIOCINQ) // FIONREAD
	if err != nil || n <= 0 {
		return nil
	}
	buf := make([]byte, n)
	got := 0
	for got < n {
		// In canonical mode, Linux makes bytes left from raw mode
		// readable at once (n_tty pushes them as a line), so this does not
		// wait.
		m, err := f.Read(buf[got:])
		if m <= 0 || err != nil {
			break
		}
		got += m
	}
	return buf[:got]
}
