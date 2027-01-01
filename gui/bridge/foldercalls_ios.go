//go:build ios

package main

// The C helpers live here, and not in folders_ios.go, as in poll.go.

/*
#include <stdlib.h>
typedef void (*govi_ask_fn)(long long request, const char *name, const char *path);
typedef void (*govi_cancel_fn)(long long request);
typedef char *(*govi_release_fn)(const char *name);
typedef char *(*govi_list_fn)(void);
static void goviAskFolder(void *f, long long request, const char *name, const char *path) {
	((govi_ask_fn)f)(request, name, path);
}
static void goviCancelFolder(void *f, long long request) { ((govi_cancel_fn)f)(request); }
static char *goviReleaseFolder(void *f, const char *name) { return ((govi_release_fn)f)(name); }
static char *goviListFolders(void *f) { return ((govi_list_fn)f)(); }
*/
import "C"

import (
	"encoding/json"
	"errors"
	"unsafe"

	"github.com/goexvi-ctrl/smsh/shell"

	"govi/gui/smshrun"
)

// folderHost makes the app's C functions, as GoviSetFolders has them, a
// FolderHost.
func folderHost(ask, cancel, release, list unsafe.Pointer) smshrun.FolderHost {
	return smshrun.FolderHost{
		Ask: func(request int64, name, path string) {
			n, p := C.CString(name), C.CString(path)
			defer C.free(unsafe.Pointer(n))
			defer C.free(unsafe.Pointer(p))
			C.goviAskFolder(ask, C.longlong(request), n, p)
		},
		Cancel: func(request int64) { C.goviCancelFolder(cancel, C.longlong(request)) },
		Release: func(name string) error {
			n := C.CString(name)
			defer C.free(unsafe.Pointer(n))
			if message := takeString(C.goviReleaseFolder(release, n)); message != "" {
				return errors.New(message)
			}
			return nil
		},
		List: func() []shell.Folder {
			var folders []shell.Folder
			_ = json.Unmarshal([]byte(takeString(C.goviListFolders(list))), &folders)
			return folders
		},
	}
}

// takeString returns a string that was allocated with malloc, and frees it.
func takeString(s *C.char) string {
	defer C.free(unsafe.Pointer(s))
	return C.GoString(s)
}
