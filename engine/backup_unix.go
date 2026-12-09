//go:build unix

package engine

import (
	"os"
	"syscall"
)

// backupOpenFlags keeps the open of an existing backup from blocking on a
// FIFO put at its name after the stat.
const backupOpenFlags = syscall.O_NONBLOCK

// backupOwned is nvi file_backup's st_uid == getuid() test (the real user,
// not the effective one).
func backupOwned(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Getuid()
}
