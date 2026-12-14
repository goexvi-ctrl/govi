//go:build !linux

package tcell

import "os"

// rawLeftover is the Linux fix for keys left from raw mode (see
// rawleftover_linux.go). Elsewhere it returns nil: the BSDs, macOS among
// them, reprocess pending input when cooked mode comes back (PENDIN), so a
// CR typed in raw mode still ends the cooked line.
func rawLeftover(*os.File) []byte { return nil }
