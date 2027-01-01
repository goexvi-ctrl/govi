//go:build !unix

package engine

import (
	"os"
	"syscall"
)

// lockResult reports the outcome of an advisory file lock attempt.
type lockResult int

const (
	lockSuccess lockResult = iota
	lockUnavail
	lockFailed
)

// tryFileLock is a no-op on platforms without flock; locking is treated as
// unsupported so editing proceeds normally (matching nvi's LOCK_FAILED path).
func tryFileLock(f *os.File) lockResult { return lockFailed }

// lockedElsewhere: no locks, so nothing is known to be locked.
func lockedElsewhere(f *os.File) bool { return false }

// canWriteFile has no access(2) to consult here; the permission-bit test in
// setOpenReadonly still applies.
func canWriteFile(path string) bool { return true }

// recdirWriteErr has no access(2) here. A directory with no write bit is
// reported as EACCES; root and ACLs are not visible.
func recdirWriteErr(path string) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if fi.Mode().Perm()&0o222 == 0 {
		return syscall.EACCES
	}
	return nil
}
