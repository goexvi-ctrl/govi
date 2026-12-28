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
func backupOwned(info os.FileInfo) bool { return ownedBy(info, os.Getuid()) }

// ownedBy reports whether the file info describes belongs to the user uid.
func ownedBy(info os.FileInfo, uid int) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == uid
}
