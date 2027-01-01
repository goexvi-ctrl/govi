//go:build ios

package main

// The C helpers live here, and not in open_ios.go, as in poll.go.

/*
#include <stdlib.h>
typedef void (*govi_open_fn)(long long request, const char *items, int inShell);
typedef void (*govi_cancel_open_fn)(long long request);
typedef char *(*govi_copy_fn)(const void *text, size_t n);
typedef char *(*govi_paste_fn)(void **text, size_t *n);
static void goviStartOpen(void *f, long long request, const char *items, int inShell) {
	((govi_open_fn)f)(request, items, inShell);
}
static void goviCancelOpen(void *f, long long request) { ((govi_cancel_open_fn)f)(request); }
static char *goviCopy(void *f, const void *text, size_t n) { return ((govi_copy_fn)f)(text, n); }
static char *goviPaste(void *f, void **text, size_t *n) { return ((govi_paste_fn)f)(text, n); }
*/
import "C"

import (
	"context"
	"encoding/json"
	"errors"
	"unsafe"

	"github.com/goexvi-ctrl/smsh/shell"

	"govi/gui/smshrun"
)

// openHost makes the app's C functions, as GoviSetOpener has them, an OpenHost.
func openHost(start, cancel unsafe.Pointer) smshrun.OpenHost {
	return smshrun.OpenHost{
		Start: func(request int64, items []shell.Opened, inShell bool) {
			data, err := json.Marshal(items)
			if err != nil {
				smshrun.AnswerOpen(request, err.Error())
				return
			}
			list := C.CString(string(data))
			defer C.free(unsafe.Pointer(list))
			C.goviStartOpen(start, C.longlong(request), list, boolToC(inShell))
		},
		Cancel: func(request int64) { C.goviCancelOpen(cancel, C.longlong(request)) },
	}
}

// clipboard is a shell.Clipboard made of the app's C functions, as
// GoviSetClipboard has them.
type clipboard struct{ copy, paste unsafe.Pointer }

func (c clipboard) Copy(ctx context.Context, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	data := C.CBytes([]byte(text))
	defer C.free(data)
	return clipboardError(C.goviCopy(c.copy, data, C.size_t(len(text))))
}

// Paste may have to wait for the user. If ctx is done before, the shell drops what
// comes of it.
func (c clipboard) Paste(ctx context.Context) (string, error) {
	var text unsafe.Pointer
	var n C.size_t
	err := clipboardError(C.goviPaste(c.paste, &text, &n))
	defer C.free(text)
	return string(unsafe.Slice((*byte)(text), int(n))), err
}

func clipboardError(message *C.char) error {
	if message == nil {
		return nil
	}
	return errors.New(takeString(message))
}
