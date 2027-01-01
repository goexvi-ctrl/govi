//go:build ios

package main

import "C"

import (
	"unsafe"

	"github.com/goexvi-ctrl/smsh/shell"

	"govi/gui/smshrun"
)

// GoviSetOpener gives the shell the command open. Call it before the first
// GoviNew. The functions are called on any thread, must not wait for the main
// one, and are, in C:
//
//	void start(long long request, const char *items, int inShell);
//
// shows the items, a JSON array of {"Name": "", "Path": "", "Link": ""}, where
// Name is what was typed, and either Path, the absolute path of a file or a
// directory, or Link is not empty. GoviOpened follows. If inShell is 0 the
// main thread may be waiting for the command, so that has to come before
// anything is shown.
//
//	void cancel(long long request);
//
// ends a request that has shown nothing yet.
//
//export GoviSetOpener
func GoviSetOpener(start, cancel unsafe.Pointer) {
	smshrun.SetOpenHost(openHost(start, cancel))
}

// GoviOpened ends a request. message has a line for each item that cannot be
// shown, and is "" if there is none.
//
//export GoviOpened
func GoviOpened(request C.longlong, message *C.char) {
	smshrun.AnswerOpen(int64(request), C.GoString(message))
}

// GoviSetClipboard gives the shell pbcopy and pbpaste. Call it before the first
// GoviNew. The functions are called on any thread, must not wait for the main
// one, and are, in C:
//
//	char *copy(const void *text, size_t n);
//
// puts the n bytes of text, which are UTF-8, on the clipboard.
//
//	char *paste(void **text, size_t *n);
//
// sets *text and *n to the text on the clipboard, or leaves them alone if there is
// none. Both return a message if that fails, or NULL. What they return is freed
// with free.
//
//export GoviSetClipboard
func GoviSetClipboard(copy, paste unsafe.Pointer) {
	shell.RegisterClipboard(clipboard{copy, paste})
}
