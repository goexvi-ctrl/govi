//go:build ios

package main

import "C"

import (
	"unsafe"

	"govi/engine"
	"govi/gui/smshrun"
)

func init() { smshrun.NoMore() }

// GoviSetHome sets the home directory of the editor and of the built-in shell,
// instead of $HOME. Call it before the first GoviNew.
//
//export GoviSetHome
func GoviSetHome(dir *C.char) {
	home := C.GoString(dir)
	engine.SetHomeDir(home)
	smshrun.Home = home
}

// GoviSetTimeZone sets the local time zone from the n bytes of data that
// NSTimeZone has for it, or if there are none from its abbreviation and its
// offset from UTC in seconds. Call it at the start and when the zone changes.
//
//export GoviSetTimeZone
func GoviSetTimeZone(data unsafe.Pointer, n C.int, abbr *C.char, offset C.int) {
	setTimeZone(C.GoBytes(data, n), C.GoString(abbr), int(offset))
}

// configureEngine applies the iOS-specific engine behavior to each new editor.
func configureEngine(e *engine.Engine) {
	// Route GoVi's shell escapes through the in-process smsh shell: on iOS
	// fork/exec is forbidden and spawning /bin/sh fails, so :!cmd, the ! filter
	// operator (e.g. "!Gsh"), :r !cmd, :w !cmd, and shell filename expansion run
	// inside the app instead of erroring.
	e.SetCommandRunner(smshrun.New())
	// Documents opened in place from iCloud Drive or a Files provider carry a
	// per-file security scope: the app may write the opened file but not create
	// a sibling temp file. Writes now go into the file itself everywhere
	// (D522), so this setting no longer changes anything; it is kept so the
	// intent stays recorded.
	e.SetInPlaceWriteFallback(true)
}
