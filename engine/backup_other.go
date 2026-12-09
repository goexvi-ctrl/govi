//go:build !unix

package engine

import "os"

const backupOpenFlags = 0

// backupOwned: there is no file owner to test outside Unix.
func backupOwned(info os.FileInfo) bool { return true }
