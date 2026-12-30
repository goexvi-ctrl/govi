package engine

import (
	"errors"
	"os"
	"strings"
	"syscall"
)

// isNoFile reports whether err means that there is no file of that name, so
// that a new one is edited: nothing is there, or part of the name's path is a
// file and not a directory (nvi's file_init takes any failed stat(2) so).
func isNoFile(err error) bool {
	return os.IsNotExist(err) || errors.Is(err, syscall.ENOTDIR)
}

// notDirMsg says which part of name is not a directory, when that is why err
// happened, and is "" for any other error. nvi opens such a name as a new file
// and says nothing until the write fails with "f/x: Not a directory"; govi
// warns when it is opened, and names the f (D610).
func (e *Engine) notDirMsg(name string, err error) string {
	if !errors.Is(err, syscall.ENOTDIR) {
		return ""
	}
	for i := 1; i < len(name); i++ {
		if name[i] != '/' {
			continue
		}
		fi, err := os.Stat(e.resolvePath(strings.TrimRight(name[:i], "/")))
		if err == nil && !fi.IsDir() {
			return name[:i] + " is not a directory"
		}
	}
	return ""
}
