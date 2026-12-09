//go:build !darwin && !linux

package buffer

import "os"

// cloneSnapshot: no copy-on-write clone on this system; the snapshot is a copy.
func cloneSnapshot(src *os.File, dirs []string, fileDir string) *os.File { return nil }

// createUnlinked creates the unlinked file a copied snapshot is written to.
func createUnlinked(dir string) (*os.File, error) { return createTempUnlinked(dir) }
