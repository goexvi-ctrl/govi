//go:build ios

package main

import "C"

import (
	"encoding/json"
	"errors"
	"unsafe"

	"github.com/goexvi-ctrl/smsh/shell"

	"govi/gui/smshrun"
)

// GoviSetFolders gives the shell the command addfolder, $ICLOUD, which is the
// path of a link to iCloud Drive, and $FOLDERS, which is dir, the directory of
// the links to the folders. Call it before the first GoviNew. The
// functions are called on any thread, and are, in C:
//
//	void ask(long long request, const char *name);
//
// has the user choose a folder, and returns at once. name is that for the
// folder, or "". GoviFolderAnswer follows.
//
//	void cancel(long long request);
//
// closes the dialog of a request, if it is still open.
//
//	char *release(const char *name);
//
// gives up a folder. It returns a message if it cannot, or NULL.
//
//	char *list(void);
//
// returns the folders as JSON: [{"name": "", "path": "", "link": "", "missing":
// false}]. What these two return is freed with free.
//
//export GoviSetFolders
func GoviSetFolders(icloud, dir *C.char, ask, cancel, release, list unsafe.Pointer) {
	smshrun.ICloud = C.GoString(icloud)
	smshrun.SetFolderHost(folderHost(C.GoString(dir), ask, cancel, release, list))
}

// GoviFolderAnswer ends a request: with the folder that was added, as JSON, or
// with a message why there is none, or with NULL for both if the user chose
// none.
//
//export GoviFolderAnswer
func GoviFolderAnswer(request C.longlong, folder, message *C.char) {
	var f shell.Folder
	err := error(shell.ErrNoFolder)
	switch {
	case message != nil:
		err = errors.New(C.GoString(message))
	case folder != nil:
		err = json.Unmarshal([]byte(C.GoString(folder)), &f)
	}
	smshrun.AnswerFolder(int64(request), f, err)
}
