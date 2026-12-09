//go:build !unix

package engine

import "os"

// devIno: no device and inode numbers here; the stamp is the time alone.
func devIno(fi os.FileInfo) (dev, ino uint64, ok bool) { return 0, 0, false }
