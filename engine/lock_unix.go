//go:build unix

package engine

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// lockResult reports the outcome of an advisory file lock attempt.
type lockResult int

const (
	lockSuccess lockResult = iota // exclusive lock acquired (held via the fd)
	lockUnavail                   // another process holds the lock
	lockFailed                    // locking unsupported (e.g. some NFS): proceed
)

// tryFileLock attempts a non-blocking exclusive advisory lock on f, mirroring
// nvi's file_lock (common/exf.c): flock(LOCK_EX|LOCK_NB), where EAGAIN/
// EWOULDBLOCK means the file is locked elsewhere and any other error means
// locking is unsupported. The lock is released when f is closed.
func tryFileLock(f *os.File) lockResult {
	if f == nil {
		return lockFailed
	}
	err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if err == nil {
		return lockSuccess
	}
	if errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EWOULDBLOCK) {
		return lockUnavail
	}
	return lockFailed
}

// lockedElsewhere reports whether another descriptor holds an exclusive lock
// on f. It asks with a shared lock, so two editors that look at one file at
// the same time do not each take the other's look for a lock.
func lockedElsewhere(f *os.File) bool {
	err := unix.Flock(int(f.Fd()), unix.LOCK_SH|unix.LOCK_NB)
	return errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EWOULDBLOCK)
}

// canWriteFile reports whether access(2) permits this process to write path
// (nvi file_init's access(frp->name, W_OK) readonly test, common/exf.c).
func canWriteFile(path string) bool {
	return unix.Access(path, unix.W_OK) == nil
}

// recdirWriteErr is the errno of writing in the recovery directory, or nil
// when access(2) permits it. nvi learns this from mkstemp of its vi.XXXXXX
// backing file (common/recover.c rcv_tmp); govi does not create that file
// at open, so the check is access(2) W_OK. A full disk or a read-only
// filesystem still shows up when the recovery file is first written.
func recdirWriteErr(path string) error {
	return unix.Access(path, unix.W_OK)
}
