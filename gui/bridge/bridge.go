// Command bridge builds the govi editor engine into a C archive (libgovi.a)
// that a native host application links against. It is the embedding proof: the
// macOS AppKit app in gui/macos drives this library and renders the resulting
// character grid in a custom NSView, with the engine running in-process — no
// terminal, and no exec of nvi.
//
// The library is multi-instance: GoviStart returns an opaque handle for one
// editor (one window), and every other call takes that handle as its first
// argument, so the host can open many independent windows. Each engine is
// single-threaded by design: the host feeds input from one thread at a time,
// and a call that reaches an engine while it runs a command -- from a timer
// on another thread, or from inside the command's interrupt poll -- is held
// off by the engine's command gate (gate.go). The flow each frame is:
//
//  1. GoviStart(path) -> handle, once per window.
//  2. GoviResize(h, rows, cols) whenever the window/cell geometry changes.
//  3. Feed input with GoviKeyRune / GoviKeySpecial / GoviText / GoviInterrupt.
//  4. GoviCompose(h, rows, cols), then read GoviRowText / GoviCursor* to redraw.
//  5. Check GoviTakeBell, GoviShouldQuit, and the *Pending timers to schedule
//     a follow-up GoviFireTimeout / GoviSyncRecovery.
//  6. GoviClose(h) when the window closes.
//
// Strings returned by GoviRowText and GoviTitle are heap-allocated with C
// malloc; the caller must free() them.
package main

// #include <stdlib.h>
import "C"

import (
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"govi/engine"
	"govi/frontend/grid"
	"govi/frontend/tips"
)

// host implements engine.Frontend. Because the host application pulls the
// composed grid on demand after each input, Render only needs to note that a
// repaint is due; Bell and SetTitle latch state the host reads back.
type host struct {
	bell         C.int // GoviTakeBell
	shellPending bool  // :shell requested an interactive shell (iOS host reads it back)
	title        string

	// busy is the engine's busy message (engine.BusyIndicator), nil when
	// there is none. It is set on the engine's thread while a command runs
	// and read by the host's main thread (GoviBusyMessage), so it is atomic.
	busy atomic.Pointer[string]

	// polls counts the PollInterrupt calls in progress: a call made from
	// inside one is re-entrant (gate.go).
	polls atomic.Int32
}

func (h *host) Render(_ engine.View, _ engine.ChangeSet) {}
func (h *host) Bell()                                    { h.bell = 1 }
func (h *host) Flash()                                   { h.bell = 2 }
func (h *host) SetTitle(s string)                        { h.title = s }

// ShowBusy makes host an engine.BusyIndicator: it latches the message for the
// host to show while the command runs (GoviBusyMessage).
func (h *host) ShowBusy(msg string) {
	if msg == "" {
		h.busy.Store(nil)
		return
	}
	h.busy.Store(&msg)
}

// GoviBusyMessage returns the busy message the engine is showing while a long
// command runs (the slow look for recovery files when a file is opened:
// "Looking for recovery files; ^C to stop"), malloc'd for the caller to free,
// or NULL when there is none. Like GoviInterrupt it is safe to call while a
// command runs on another thread: the host polls it while it waits for one.
//
//export GoviBusyMessage
func GoviBusyMessage(h C.longlong) *C.char {
	in := get(h)
	if in == nil {
		return nil
	}
	p := in.fe.busy.Load()
	if p == nil {
		return nil
	}
	return C.CString(*p)
}

// deferRecoveryCheck makes GoviStart open its file without looking for
// recovery files (GoviSetDeferRecoveryCheck).
var deferRecoveryCheck bool

// GoviSetDeferRecoveryCheck (non-zero) makes GoviStart skip the look for
// recovery files when it opens its file. GoviStart runs before the window
// exists, where a slow look could neither show its busy message nor be
// stopped with ^C; the host runs it afterwards with GoviCheckRecovery, as an
// input on the engine's queue. Later opens (:e, :n) look as usual.
//
//export GoviSetDeferRecoveryCheck
func GoviSetDeferRecoveryCheck(on C.int) { deferRecoveryCheck = on != 0 }

// GoviCheckRecovery looks for recovery files for the file being edited, as
// opening it does, and puts "recovery file exists" on the message line when
// there is one. It is a command like any input: the host runs it on the
// engine's queue, polling GoviBusyMessage and forwarding ^C to GoviInterrupt
// while it runs, then recomposes.
//
//export GoviCheckRecovery
func GoviCheckRecovery(h C.longlong) {
	if in := get(h); in != nil {
		in.command(in.eng.CheckRecovery)
	}
}

// instance is one editor: an engine, its frontend, the last composed grid, and
// the host-side selection state. Instances are keyed by an integer handle so no
// Go pointer crosses the C boundary.
type instance struct {
	eng  *engine.Engine
	fe   *host
	gate gate // holds off calls made while a command runs (gate.go)

	// mu guards the bridge's own state below: the composed grid, the
	// selection the host sets, and the answers queries remember. It is
	// separate from the gate so the host can repaint the last grid while a
	// command runs.
	mu     sync.Mutex
	last   map[string]any // remembered answers (gate.go remembered)
	gr     grid.Grid
	gridOK bool
	rows   int
	cols   int

	bufSelActive bool
	bufSelA      engine.Pos
	bufSelB      engine.Pos

	screenSelActive bool
	screenSelLinear bool // false = axis-aligned rectangle; true = reading-order
	screenSelA      grid.Cell
	screenSelB      grid.Cell

	tips tips.Cache // tooltipfile contents, reloaded when the file changes

	saveErr   string             // why the last save failed (GoviSaveError)
	closeFile engine.UnsavedFile // the file a close check is at (closecheck.go)

	// win is the window whose cut buffers the tab uses, nil until
	// arrangeTabs places it. windowsMu guards it (buffers.go).
	win *tabWindow
}

// instMu guards insts and nextHandle. The GUI host now runs each editor's input
// on its own serial queue (so a long command does not freeze the UI and a ^C can
// reach Engine.Interrupt), so get may be called from a window's queue thread
// concurrently with GoviStart/GoviClose on the main thread. Each engine is still
// single-threaded (its gate sees to that); only the handle table is shared.
var (
	instMu     sync.RWMutex
	insts      = map[int64]*instance{}
	nextHandle int64
)

// defaultMode is the GUI's selection-mode default applied to each new engine
// before LoadStartup, so an .exrc :set mode can still override it. The host sets
// it from its Settings via GoviSetDefaultMode.
var defaultMode = "contextual"

// GoviSetDefaultMode sets the selection mode applied to engines created afterward.
//
//export GoviSetDefaultMode
func GoviSetDefaultMode(mode *C.char) { defaultMode = C.GoString(mode) }

// hostRecdir is a host-supplied default recovery directory applied to engines
// created afterward (before LoadStartup, so an .exrc :set recdir still
// overrides it). Sandboxed hosts (the iPadOS app) set it because the engine's
// built-in /var/tmp/vi.recover is not writable in an app container.
var hostRecdir = ""

// GoviSetDefaultRecdir sets the recovery directory applied to engines created
// afterward. Empty keeps the engine's built-in default.
//
//export GoviSetDefaultRecdir
func GoviSetDefaultRecdir(dir *C.char) { hostRecdir = C.GoString(dir) }

// GoviSetPollFunc registers a host callback (a C function pointer of type
// void (*)(void), passed as void*) that the engine invokes periodically from
// inside long CPU-bound commands (:g, :s, searches). A single-threaded host
// uses it to pump its run loop so a pending ^C can arrive and be forwarded to
// GoviInterrupt, which aborts the command. The callback runs on the engine's
// thread, re-entrantly inside the command: the host must not feed engine input
// from it (queue anything but the ^C for later).
//
//export GoviSetPollFunc
func GoviSetPollFunc(f unsafe.Pointer) { pollFn = f }

// modeCode maps a selection-mode name to the GUI's 0/1/2 code.
func modeCode(name string) C.int {
	switch name {
	case "terminal":
		return 0
	case "gui":
		return 1
	default:
		return 2 // contextual
	}
}

// modeName maps a 0/1/2 code back to a selection-mode name.
func modeName(code C.int) string {
	switch code {
	case 0:
		return "terminal"
	case 1:
		return "gui"
	default:
		return "contextual"
	}
}

// GoviMode returns this editor's selection mode as 0=terminal, 1=gui,
// 2=contextual.
//
//export GoviMode
func GoviMode(h C.longlong) C.int {
	in := get(h)
	if in == nil {
		return 2
	}
	return remembered(in, "mode", C.int(2), func() C.int {
		return modeCode(in.eng.StrOption("mode"))
	})
}

// GoviSetMode sets this editor's selection mode (0/1/2), e.g. when the Settings
// dialog changes while the window is open. During a command the newest mode
// is set when the command ends.
//
//export GoviSetMode
func GoviSetMode(h C.longlong, mode C.int) {
	in := get(h)
	if in == nil {
		return
	}
	name := modeName(mode)
	if in.beginCommand(func(g *gate) { g.mode = name }) {
		defer in.end()
		_ = in.eng.SetStrOption("mode", name)
	}
}

// GoviInsertActive reports whether the editor is in insert (or replace) mode,
// which mode=contextual uses to decide if a selection captures input.
//
//export GoviInsertActive
func GoviInsertActive(h C.longlong) C.int {
	in := get(h)
	if in == nil {
		return 0
	}
	return remembered(in, "insert", C.int(0), func() C.int {
		var active bool
		in.eng.WithView(func(v engine.View) {
			active = v.Mode() == engine.ModeInsert || v.Mode() == engine.ModeReplace
		})
		return boolToC(active)
	})
}

func get(h C.longlong) *instance {
	instMu.RLock()
	defer instMu.RUnlock()
	return insts[int64(h)]
}

func main() {} // required for c-archive builds

func init() { engine.TuneGC() }

// GoviStart creates an editor and opens path (empty path starts a scratch
// buffer). foreground and background are host defaults for new tabs (#RGB,
// #RRGGBB, or a color name; empty means system default). Startup files and
// :set may override them per tab. What the startup files print, their errors
// above all, is shown on the first screen. Returns a handle, or 0 on error, with
// the reason in GoviStartError.
//
//export GoviStart
func GoviStart(path, foreground, background, cwd *C.char, silent C.int) C.longlong {
	setStartError("")
	in := &instance{fe: &host{}}
	in.eng = engine.New(in.fe, engine.Options{})
	configureEngine(in.eng)
	_ = in.eng.SetStrOption("foreground", cString(foreground))
	_ = in.eng.SetStrOption("background", cString(background))
	// Apply the GUI's selection-mode default before LoadStartup so an .exrc :set
	// mode can still override it.
	_ = in.eng.SetStrOption("mode", defaultMode)
	if hostRecdir != "" {
		_ = in.eng.SetStrOption("recdir", hostRecdir)
	}
	// Set the working directory before LoadStartup so a project-local ./.nexrc or
	// .exrc (e.g. one that sets background) is read from the directory govi -g was
	// run in, not the app's launch cwd ("/"). The host passes cwd from the
	// validated govi:// payload (or the configured initial dir for new windows).
	if c := C.GoString(cwd); c != "" {
		in.eng.SetLaunchContext(engine.LaunchContext{Cwd: c})
	}
	p := C.GoString(path)
	// silent (-s) skips startup files / EXINIT, matching the terminal frontend.
	if silent == 0 {
		in.eng.ShowStartupOnScreen()
		if ignoreStartupQuit {
			in.eng.IgnoreStartupQuit()
		}
		if err := in.eng.LoadStartup(); err != nil {
			// A startup file that cannot be read ends the editor (D391).
			setStartError(engine.MessageText(err.Error()))
			abandonStart(in)
			return 0
		}
		if in.eng.ShouldQuit() {
			// A startup file that quits (":e" then ":q") has already created
			// the vi.XXXXXX temp an unnamed edit uses. Close drops it (D444).
			setStartError("A startup file (.exrc or EXINIT) quit the editor.")
			abandonStart(in)
			return 0
		}
	}
	in.eng.InitCwd()
	if in.eng.StartupFile() {
		// A startup command (:e, :n, :tag in an exrc file) edited a
		// file: it is the first file, and the requested one follows it
		// in the argument list, as in the terminal (D388).
		if p != "" {
			in.eng.FollowStartupFile([]string{p})
		}
	} else if p != "" {
		if deferRecoveryCheck {
			in.eng.SetRecoveryCheck(false)
		}
		err := in.eng.Open(p)
		in.eng.SetRecoveryCheck(true)
		if err != nil {
			setStartError(engine.MessageText(err.Error()))
			abandonStart(in)
			return 0
		}
	}
	instMu.Lock()
	nextHandle++
	h := nextHandle
	insts[h] = in
	instMu.Unlock()
	return C.longlong(h)
}

// ignoreStartupQuit keeps a startup file that quits, or cannot be read, from
// ending the editor. On the iPad such a .exrc could not be corrected: only the
// app itself can open it.
var ignoreStartupQuit = runtime.GOOS == "ios"

// startError is why the last GoviStart failed, "" when it did not.
var startError string

func setStartError(msg string) {
	instMu.Lock()
	startError = msg
	instMu.Unlock()
}

// GoviStartError returns why the last GoviStart failed, for the host's alert
// (malloc'd; the caller frees it).
//
//export GoviStartError
func GoviStartError() *C.char {
	instMu.RLock()
	defer instMu.RUnlock()
	return C.CString(startError)
}

// abandonStart closes an engine GoviStart will not hand back. Every failure
// path has to, or the temporary file a startup :edit created is left in
// $TMPDIR (D444). The instance was never registered, so this is not GoviClose.
func abandonStart(in *instance) {
	if in != nil {
		in.close()
	}
}

// startForTest calls GoviStart with Go strings. A _test.go file cannot import
// "C" in this package: it uses //export.
func startForTest(path, foreground, background, cwd string, silent int) int64 {
	cpath := C.CString(path)
	cfore := C.CString(foreground)
	cback := C.CString(background)
	ccwd := C.CString(cwd)
	defer C.free(unsafe.Pointer(cpath))
	defer C.free(unsafe.Pointer(cfore))
	defer C.free(unsafe.Pointer(cback))
	defer C.free(unsafe.Pointer(ccwd))
	return int64(GoviStart(cpath, cfore, cback, ccwd, C.int(silent)))
}

// GoviSetCwd sets the editor's working directory (per tab), used for relative
// :e/:r/:w and :!cmd. The host passes the cwd from a validated govi:// launch
// payload; empty editors are left at the engine's default cwd.
//
//export GoviSetCwd
func GoviSetCwd(h C.longlong, cwd *C.char) {
	if in := get(h); in != nil {
		dir := C.GoString(cwd)
		in.command(func() { in.eng.SetCwd(dir) })
	}
}

// GoviSetTemporary marks the editor's buffer as backed by a throwaway temp file
// (govi -g with no file): quitting then warns and discards like nvi instead of
// silently writing the soon-deleted temp.
//
//export GoviSetTemporary
func GoviSetTemporary(h C.longlong) {
	if in := get(h); in != nil {
		in.command(in.eng.SetTemporary)
	}
}

// GoviIsTemporary reports whether this editor's buffer is a throwaway temp file
// (govi -g with no file), so the host can warn that closing discards it.
//
//export GoviIsTemporary
func GoviIsTemporary(h C.longlong) C.int {
	in := get(h)
	if in == nil {
		return 0
	}
	return remembered(in, "temporary", C.int(0), func() C.int {
		return boolToC(in.eng.IsTemporary())
	})
}

// GoviTempPending reports whether closing would discard a temporary buffer that
// holds content (true even after :w, since the temp is still thrown away). The
// host warns on close/quit when this or GoviModified is set.
//
//export GoviTempPending
func GoviTempPending(h C.longlong) C.int {
	in := get(h)
	if in == nil {
		return 0
	}
	return remembered(in, "temppending", C.int(0), func() C.int {
		return boolToC(in.eng.TempDiscardPending())
	})
}

// GoviCwd returns this editor's working directory (malloc'd; caller frees).
//
//export GoviCwd
func GoviCwd(h C.longlong) *C.char {
	if in := get(h); in != nil {
		return C.CString(remembered(in, "cwd", "", func() string {
			in.eng.InitCwd()
			return in.eng.Cwd()
		}))
	}
	return C.CString("")
}

// GoviForegroundSpec returns this tab's foreground color spec (malloc'd;
// caller frees). Empty means system default.
//
//export GoviForegroundSpec
func GoviForegroundSpec(h C.longlong) *C.char {
	if in := get(h); in != nil {
		return C.CString(remembered(in, "foreground", "", func() string {
			return in.eng.StrOption("foreground")
		}))
	}
	return C.CString("")
}

// GoviBackgroundSpec returns this tab's background color spec (malloc'd;
// caller frees). Empty means system default.
//
//export GoviBackgroundSpec
func GoviBackgroundSpec(h C.longlong) *C.char {
	if in := get(h); in != nil {
		return C.CString(remembered(in, "background", "", func() string {
			return in.eng.StrOption("background")
		}))
	}
	return C.CString("")
}

// GoviClose disposes of an editor and releases its file handle. The handle
// is invalid at once; called while the editor runs a command (from inside
// its interrupt poll), the engine is closed when the command ends.
//
//export GoviClose
func GoviClose(h C.longlong) {
	instMu.Lock()
	in := insts[int64(h)]
	delete(insts, int64(h))
	instMu.Unlock()
	if in != nil {
		in.close()
	}
}

// GoviResize sets the viewport geometry. rows is the full window height in
// cells including the status row; cols is the width in cells. During a
// command the newest size is set when the command ends.
//
//export GoviResize
func GoviResize(h C.longlong, rows, cols C.int) {
	in := get(h)
	if in == nil {
		return
	}
	tr := int(rows) - 1 // the engine reserves the status row itself
	if tr < 1 {
		tr = 1
	}
	if in.beginCommand(func(g *gate) { g.resize = &[2]int{tr, int(cols)} }) {
		defer in.end()
		in.eng.Resize(tr, int(cols))
	}
}

// GoviKeyRune feeds a typed character with optional modifiers (bit flags
// matching engine.Mod: 1=Ctrl, 2=Alt, 4=Shift).
//
//export GoviKeyRune
func GoviKeyRune(h C.longlong, r C.int, mods C.int) {
	if in := get(h); in != nil {
		in.command(func() { in.eng.Input(engine.KeyEvent{Rune: rune(r), Mods: engine.Mod(mods)}) })
	}
}

// GoviKeySpecial feeds a non-text key. key matches the engine.SpecialKey
// enumeration (1=Escape, 2=Enter, 3=Tab, 4=Backspace, 5=Delete, 6=Up, 7=Down,
// 8=Left, 9=Right, 10=Home, 11=End, 12=PageUp, 13=PageDown, 14=Insert).
//
//export GoviKeySpecial
func GoviKeySpecial(h C.longlong, key C.int, mods C.int) {
	if in := get(h); in != nil {
		in.command(func() { in.eng.Input(engine.KeyEvent{Key: engine.SpecialKey(key), Mods: engine.Mod(mods)}) })
	}
}

// GoviText feeds a paste: literal text in insert mode, elsewhere keys that
// bypass map expansion (engine.StringEvent).
//
//export GoviText
func GoviText(h C.longlong, s *C.char) {
	if in := get(h); in != nil {
		text := C.GoString(s)
		in.command(func() { in.eng.Input(engine.StringEvent{Text: text}) })
	}
}

// GoviInterrupt records the user's ^C out of band. Engine.Interrupt touches only
// the atomic interrupt flag and the interrupt channel, so -- uniquely among the
// engine entry points -- it is safe to call concurrently with a command running
// on another thread. The GUI host calls it from the main thread while a long
// command runs on its serial engine queue, so an in-progress search / :s / :g /
// :! observes the ^C and aborts.
//
// It deliberately does NOT feed an InterruptEvent here: the between-commands
// colon-line cancel is delivered as the ordinary ^C key (GoviKeyRune 3) on the
// engine queue, which must be serialized behind any command already running
// there rather than mutating engine state from this concurrent call.
//
//export GoviInterrupt
func GoviInterrupt(h C.longlong) {
	if in := get(h); in != nil {
		in.eng.Interrupt()
	}
}

// GoviFireTimeout delivers a timeout event, resolving an ambiguous map prefix
// or clearing a showmatch flash.
//
//export GoviFireTimeout
func GoviFireTimeout(h C.longlong) {
	if in := get(h); in != nil {
		in.command(func() { in.eng.Input(engine.TimeoutEvent{}) })
	}
}

// GoviShouldQuit reports whether a quit command was issued (host should close
// the window).
//
//export GoviShouldQuit
func GoviShouldQuit(h C.longlong) C.int {
	in := get(h)
	if in == nil {
		return 0
	}
	return query(in, C.int(0), func() C.int { return boolToC(in.eng.ShouldQuit()) })
}

// GoviClearQuit resets the quit flag after the host aborts closing a window.
//
//export GoviClearQuit
func GoviClearQuit(h C.longlong) {
	if in := get(h); in != nil {
		in.command(in.eng.ClearQuit)
	}
}

// GoviModified reports whether the buffer has unsaved changes. While a
// command runs it says it has: the command may be changing it. After a
// failed write it says so too (engine WriteFailed, D523), so closing the
// window asks first.
//
//export GoviModified
func GoviModified(h C.longlong) C.int {
	in := get(h)
	if in == nil {
		return 0
	}
	return query(in, C.int(1), func() C.int {
		mod := false
		in.eng.WithView(func(v engine.View) { mod = v.Modified() })
		return boolToC(mod || in.eng.WriteFailed())
	})
}

// GoviSave writes the buffer to path (NULL or "" uses the current file), as
// :w does: a read-only file, and a file that exists under a name :f gave the
// buffer, are not written. Returns 0 on success, 1 on error, which includes
// being called while a command runs (a half-done buffer is not written);
// GoviSaveError says why.
//
//export GoviSave
func GoviSave(h C.longlong, path *C.char) C.int {
	in := get(h)
	if in == nil {
		return 1
	}
	p := ""
	if path != nil {
		p = C.GoString(path)
	}
	var err error
	ran := in.command(func() { err = in.eng.Save(p) })
	return in.saved(ran, err)
}

// GoviSaveAs renames the buffer to path and writes it there (:f path then :w).
// Returns 0 on success, 1 on error (as GoviSave).
//
//export GoviSaveAs
func GoviSaveAs(h C.longlong, path *C.char) C.int {
	in := get(h)
	if in == nil || path == nil {
		return 1
	}
	p := C.GoString(path)
	var err error
	ran := in.command(func() { err = in.eng.SaveAs(p) })
	return in.saved(ran, err)
}

// GoviMapTimeoutMS is how long, in milliseconds, to wait for another key
// while GoviMapPending before calling GoviFireTimeout (the keytime and
// escapetime options); 0 means wait for the next key with no timeout
// (notimeout).
//
//export GoviMapTimeoutMS
func GoviMapTimeoutMS(h C.longlong) C.int {
	if in := get(h); in != nil {
		return query(in, C.int(0), func() C.int { return C.int(in.eng.MapTimeout().Milliseconds()) })
	}
	return 0
}

// GoviMapPending reports whether input is buffered awaiting more keys.
//
//export GoviMapPending
func GoviMapPending(h C.longlong) C.int {
	in := get(h)
	if in == nil {
		return 0
	}
	return query(in, C.int(0), func() C.int { return boolToC(in.eng.MapPending()) })
}

// GoviMatchPending reports whether a showmatch bracket flash is active.
//
//export GoviMatchPending
func GoviMatchPending(h C.longlong) C.int {
	in := get(h)
	if in == nil {
		return 0
	}
	return query(in, C.int(0), func() C.int { return boolToC(in.eng.MatchPending()) })
}

// GoviMatchTimeMS returns the showmatch flash duration in milliseconds. 0
// means the flash lasts until the next key: arm no timer (D370).
//
//export GoviMatchTimeMS
func GoviMatchTimeMS(h C.longlong) C.int {
	if in := get(h); in != nil {
		return query(in, C.int(0), func() C.int { return C.int(in.eng.MatchTime() * 100) })
	}
	return 0
}

// GoviNeedsRecoverySync reports whether the recovery file should be flushed.
//
//export GoviNeedsRecoverySync
func GoviNeedsRecoverySync(h C.longlong) C.int {
	in := get(h)
	if in == nil {
		return 0
	}
	return query(in, C.int(0), func() C.int { return boolToC(in.eng.NeedsRecoverySync()) })
}

// GoviSyncRecovery flushes pending changes to the recovery file.
//
//export GoviSyncRecovery
func GoviSyncRecovery(h C.longlong) {
	if in := get(h); in != nil {
		in.command(in.eng.SyncRecovery)
	}
}

// GoviTakeBell returns whether a bell occurred since the last call: 0 for none,
// 1 for one to sound, and 2 for one to show by flashing the view (the flash
// option).
//
//export GoviTakeBell
func GoviTakeBell(h C.longlong) C.int {
	in := get(h)
	if in == nil {
		return 0
	}
	return query(in, C.int(0), func() C.int {
		bell := in.fe.bell
		in.fe.bell = 0
		return bell
	})
}

// GoviTakeShell returns 1 and clears the flag if :shell was requested since the
// last call. The iOS host reads it back after feeding input (like GoviTakeBell)
// and presents its in-app shell view; other hosts run the shell inside RunShell
// and never latch it.
//
//export GoviTakeShell
func GoviTakeShell(h C.longlong) C.int {
	in := get(h)
	if in == nil {
		return 0
	}
	return query(in, C.int(0), func() C.int {
		if !in.fe.shellPending {
			return 0
		}
		in.fe.shellPending = false
		return 1
	})
}

// GoviTitle returns the desired window title (malloc'd; caller frees).
//
//export GoviTitle
func GoviTitle(h C.longlong) *C.char {
	if in := get(h); in != nil {
		return C.CString(remembered(in, "title", "", func() string { return in.fe.title }))
	}
	return C.CString("")
}

// GoviCompose lays out the current view into a rows x cols grid cached for the
// row/cursor accessors. While a command runs it keeps the last grid.
//
//export GoviCompose
func GoviCompose(h C.longlong, rows, cols C.int) {
	in := get(h)
	if in == nil {
		return
	}
	// Composing only reads the engine; a failed layout leaves no grid (the
	// host draws nothing) rather than a half-styled one.
	defer recoverQuery("GoviCompose", func() {
		in.mu.Lock()
		in.gridOK = false
		in.mu.Unlock()
	})
	if !in.beginQuery() {
		return
	}
	defer in.end()
	in.mu.Lock()
	defer in.mu.Unlock()
	in.rows, in.cols = int(rows), int(cols)
	var sel *grid.Selection
	if in.bufSelActive {
		sel = &grid.Selection{A: in.bufSelA, B: in.bufSelB}
	}
	in.gridOK = false
	in.eng.WithView(func(v engine.View) {
		in.gr = grid.ComposeSel(v, int(rows), int(cols), sel)
		if in.screenSelActive {
			ss := &grid.ScreenSelection{A: in.screenSelA, B: in.screenSelB}
			if in.screenSelLinear {
				// View-aware so the line-number gutter is not highlighted on a
				// multi-row selection's continuation rows.
				grid.ApplyScreenLinearSelView(&in.gr, v, int(rows), int(cols), ss)
			} else {
				grid.ApplyScreenSel(&in.gr, ss)
			}
		}
	})
	in.gridOK = true
}

// GoviRows / GoviCols return the cached grid dimensions.
//
//export GoviRows
func GoviRows(h C.longlong) C.int {
	if in := get(h); in != nil {
		in.mu.Lock()
		defer in.mu.Unlock()
		if in.gridOK {
			return C.int(in.gr.Rows)
		}
	}
	return 0
}

//export GoviCols
func GoviCols(h C.longlong) C.int {
	if in := get(h); in != nil {
		in.mu.Lock()
		defer in.mu.Unlock()
		if in.gridOK {
			return C.int(in.gr.Cols)
		}
	}
	return 0
}

// GoviRowText returns row y of the cached grid as a UTF-8 string with blank
// cells rendered as spaces and trailing blanks trimmed (malloc'd; caller frees).
//
//export GoviRowText
func GoviRowText(h C.longlong, y C.int) (out *C.char) {
	defer recoverQuery("GoviRowText", func() { out = C.CString("") })
	in := get(h)
	if in == nil {
		return C.CString("")
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	if !in.gridOK || int(y) < 0 || int(y) >= in.gr.Rows {
		return C.CString("")
	}
	runes := make([]rune, 0, in.gr.Cols)
	last := 0
	for x := 0; x < in.gr.Cols; x++ {
		gl := in.gr.At(x, int(y))
		r := gl.Rune
		if r == 0 {
			runes = append(runes, ' ')
			continue
		}
		runes = append(runes, r)
		runes = append(runes, gl.Comb...)
		last = len(runes)
	}
	if last == 0 {
		return C.CString("")
	}
	return C.CString(string(runes[:last]))
}

// GoviRowStyle returns a string the same length as GoviRowText's row in which
// each character says how that cell is highlighted: '0' not at all, '1' an error
// message in reverse video, '2' the selection (also over an error message), '3'
// the standout text of a split screen's status line or of the divider above ex
// output. Trailing '0's are left out. (malloc'd; caller frees).
//
//export GoviRowStyle
func GoviRowStyle(h C.longlong, y C.int) (out *C.char) {
	defer recoverQuery("GoviRowStyle", func() { out = C.CString("") })
	in := get(h)
	if in == nil {
		return C.CString("")
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	if !in.gridOK || int(y) < 0 || int(y) >= in.gr.Rows {
		return C.CString("")
	}
	flags := make([]byte, in.gr.Cols)
	last := -1
	for x := 0; x < in.gr.Cols; x++ {
		switch st := in.gr.At(x, int(y)).Style; {
		case st&engine.StyleReverse == 0:
			flags[x] = '0'
			continue
		case st&grid.StyleSelected != 0:
			flags[x] = '2'
		case st&grid.StyleDivider != 0:
			flags[x] = '3'
		default:
			flags[x] = '1'
		}
		last = x
	}
	return C.CString(string(flags[:last+1]))
}

// GoviCellToPos maps a screen cell (x, y) to the buffer caret it sits on in
// the active pane, writing the 1-based line into *line and the rune index into
// *col. Coordinates are clamped into the pane, so a drag that leaves it keeps
// extending from the pane edge.
//
//export GoviCellToPos
func GoviCellToPos(h C.longlong, x, y C.int, line *C.longlong, col *C.int) {
	defer recoverQuery("GoviCellToPos", nil)
	in := get(h)
	if in == nil || !in.beginQuery() {
		return
	}
	defer in.end()
	in.eng.WithView(func(v engine.View) {
		p := grid.LocateActive(v, int(x), int(y))
		*line, *col = C.longlong(p.Line), C.int(p.Col)
	})
}

// GoviWordRange writes the caret range a double-click at cell (x, y) selects
// (word under the cursor) into the out-params.
//
//export GoviWordRange
func GoviWordRange(h C.longlong, x, y C.int, l1 *C.longlong, c1 *C.int, l2 *C.longlong, c2 *C.int) {
	defer recoverQuery("GoviWordRange", nil)
	in := get(h)
	if in == nil || !in.beginQuery() {
		return
	}
	defer in.end()
	in.eng.WithView(func(v engine.View) {
		p := grid.LocateActive(v, int(x), int(y))
		a, b := in.eng.WordRange(p.Line, p.Col)
		*l1, *c1 = C.longlong(a.Line), C.int(a.Col)
		*l2, *c2 = C.longlong(b.Line), C.int(b.Col)
	})
}

// GoviLineRange writes the caret range a triple-click at cell (x, y) selects
// (the whole logical line) into the out-params.
//
//export GoviLineRange
func GoviLineRange(h C.longlong, x, y C.int, l1 *C.longlong, c1 *C.int, l2 *C.longlong, c2 *C.int) {
	defer recoverQuery("GoviLineRange", nil)
	in := get(h)
	if in == nil || !in.beginQuery() {
		return
	}
	defer in.end()
	in.eng.WithView(func(v engine.View) {
		p := grid.LocateActive(v, int(x), int(y))
		a, b := in.eng.LineSelectRange(p.Line)
		*l1, *c1 = C.longlong(a.Line), C.int(a.Col)
		*l2, *c2 = C.longlong(b.Line), C.int(b.Col)
	})
}

// GoviSetSelection sets (active != 0) or clears the buffer caret range [a, b)
// drawn highlighted on the next GoviCompose. Clears any screen selection.
//
//export GoviSetSelection
func GoviSetSelection(h C.longlong, active C.int, l1 C.longlong, c1 C.int, l2 C.longlong, c2 C.int) {
	in := get(h)
	if in == nil {
		return
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	in.bufSelActive = active != 0
	in.bufSelA = engine.Pos{Line: int64(l1), Col: int(c1)}
	in.bufSelB = engine.Pos{Line: int64(l2), Col: int(c2)}
	if active != 0 {
		in.screenSelActive = false
	}
}

// GoviSetScreenSelection sets or clears a screen-cell selection. active: 0=none,
// 1=axis-aligned rectangle (Option-drag), 2=reading-order (overlay/ex drag).
// Corners may be given in either order. Clears any buffer selection.
//
//export GoviSetScreenSelection
func GoviSetScreenSelection(h C.longlong, active, linear C.int, ax, ay, bx, by C.int) {
	in := get(h)
	if in == nil {
		return
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	in.screenSelActive = active != 0
	in.screenSelLinear = linear != 0
	in.screenSelA = grid.Cell{X: int(ax), Y: int(ay)}
	in.screenSelB = grid.Cell{X: int(bx), Y: int(by)}
	if active != 0 {
		in.bufSelActive = false
	}
}

// GoviScreenRangeText returns rectangular screen selection text (malloc'd;
// caller frees).
//
//export GoviScreenRangeText
func GoviScreenRangeText(h C.longlong, ax, ay, bx, by C.int) (out *C.char) {
	defer recoverQuery("GoviScreenRangeText", func() { out = C.CString("") })
	in := get(h)
	if in == nil {
		return C.CString("")
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	if !in.gridOK {
		return C.CString("")
	}
	sel := grid.ScreenSelection{
		A: grid.Cell{X: int(ax), Y: int(ay)},
		B: grid.Cell{X: int(bx), Y: int(by)},
	}
	return C.CString(grid.ScreenRangeText(in.gr, sel))
}

// GoviScreenLinearRangeText returns reading-order screen selection text
// (malloc'd; caller frees).
//
//export GoviScreenLinearRangeText
func GoviScreenLinearRangeText(h C.longlong, ax, ay, bx, by C.int) (out *C.char) {
	defer recoverQuery("GoviScreenLinearRangeText", func() { out = C.CString("") })
	in := get(h)
	if in == nil {
		return C.CString("")
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	if !in.gridOK {
		return C.CString("")
	}
	sel := grid.ScreenSelection{
		A: grid.Cell{X: int(ax), Y: int(ay)},
		B: grid.Cell{X: int(bx), Y: int(by)},
	}
	return C.CString(grid.ScreenLinearRangeText(in.gr, sel))
}

// GoviScreenToBuffer maps screen cell (x, y) to a buffer caret. Returns 1 and
// writes *line/*col when the cell is editable buffer text; 0 otherwise.
//
//export GoviScreenToBuffer
func GoviScreenToBuffer(h C.longlong, x, y C.int, line *C.longlong, col *C.int) (out C.int) {
	defer recoverQuery("GoviScreenToBuffer", func() { out = 0 })
	in := get(h)
	if in == nil || !in.beginQuery() {
		return 0
	}
	defer in.end()
	var p engine.Pos
	var ok bool
	in.eng.WithView(func(v engine.View) {
		p, ok = grid.ScreenToBufferActive(v, int(x), int(y))
	})
	if !ok {
		return 0
	}
	*line, *col = C.longlong(p.Line), C.int(p.Col)
	return 1
}

// GoviSelectionEditRange writes the buffer caret range [a, b) covering the
// current screen selection's text, for cut/paste-over/delete/replace-on-type.
// Returns 1 only when the selection is a reading-order (linear) selection lying
// entirely on buffer rows; 0 for block selections or any selection touching a
// non-buffer cell (status, ~, gutter endpoint, overlay, ex transcript).
//
//export GoviSelectionEditRange
func GoviSelectionEditRange(h C.longlong, l1 *C.longlong, c1 *C.int, l2 *C.longlong, c2 *C.int) (out C.int) {
	defer recoverQuery("GoviSelectionEditRange", func() { out = 0 })
	in := get(h)
	if in == nil {
		return 0
	}
	in.mu.Lock()
	ok := in.screenSelActive && in.screenSelLinear
	sel := grid.ScreenSelection{A: in.screenSelA, B: in.screenSelB}
	in.mu.Unlock()
	if !ok || !in.beginQuery() {
		return 0
	}
	defer in.end()
	var a, b engine.Pos
	in.eng.WithView(func(v engine.View) {
		a, b, ok = grid.SelectionEditRangeActive(v, sel)
	})
	if !ok {
		return 0
	}
	*l1, *c1 = C.longlong(a.Line), C.int(a.Col)
	*l2, *c2 = C.longlong(b.Line), C.int(b.Col)
	return 1
}

// GoviScroll scrolls the viewport by delta lines (positive = toward the end of
// the file) for wheel/trackpad scrolling, without moving the cursor.
//
//export GoviScroll
func GoviScroll(h C.longlong, delta C.int) {
	if in := get(h); in != nil {
		in.command(func() { in.eng.ScrollLines(int(delta)) })
	}
}

// Panes. Split screens are addressed by their index in display order
// (top-to-bottom, then left-to-right); a lone screen is pane 0 covering the
// whole grid. These back the host's per-pane scroll bars, click-to-focus, and
// draggable split dividers.

// GoviPaneCount returns the number of displayed panes.
//
//export GoviPaneCount
func GoviPaneCount(h C.longlong) C.int {
	in := get(h)
	if in == nil {
		return 0
	}
	return remembered(in, "panes", C.int(0), func() C.int { return C.int(in.eng.PaneCount()) })
}

// GoviPaneGeom writes pane i's placement in grid cells: text-area origin
// (*roff, *coff) and extent (*rows text rows by *cols columns; the status row
// sits at *roff + *rows), and whether it is the active pane. Returns 1, or 0
// when the pane does not exist.
//
//export GoviPaneGeom
func GoviPaneGeom(h C.longlong, i C.int, roff, coff, rows, cols, active *C.int) (out C.int) {
	defer recoverQuery("GoviPaneGeom", func() { out = 0 })
	in := get(h)
	if in == nil || !in.beginQuery() {
		return 0
	}
	defer in.end()
	ok := false
	in.eng.WithView(func(v engine.View) {
		svs := v.Screens()
		if int(i) < 0 || int(i) >= len(svs) {
			return
		}
		sv := svs[i]
		*roff, *coff = C.int(sv.Roff()), C.int(sv.Coff())
		*rows, *cols = C.int(sv.Rows()), C.int(sv.Cols())
		*active = boolToC(sv.Active())
		ok = true
	})
	return boolToC(ok)
}

// GoviPaneScrollInfo writes pane i's scroll state: the first visible buffer
// line (*top), the buffer's line count (*lines), the pane's text rows
// (*viewRows), and whether a scroll bar applies (*scrollable; 0 in ex (Q)
// transcript mode). Returns 1, or 0 when the pane does not exist.
//
//export GoviPaneScrollInfo
func GoviPaneScrollInfo(h C.longlong, i C.int, top, lines *C.longlong, viewRows, scrollable *C.int) (out C.int) {
	defer recoverQuery("GoviPaneScrollInfo", func() { out = 0 })
	in := get(h)
	if in == nil || !in.beginQuery() {
		return 0
	}
	defer in.end()
	ok := false
	in.eng.WithView(func(v engine.View) {
		svs := v.Screens()
		if int(i) < 0 || int(i) >= len(svs) {
			return
		}
		sv := svs[i]
		*top = C.longlong(sv.Viewport().Top)
		*lines = C.longlong(sv.LineCount())
		*viewRows = C.int(sv.Rows())
		*scrollable = boolToC(sv.Mode() != engine.ModeExText)
		ok = true
	})
	return boolToC(ok)
}

// GoviPaneScrollBy scrolls pane i by delta lines without moving the cursor
// (the wheel scrolls the pane under the pointer).
//
//export GoviPaneScrollBy
func GoviPaneScrollBy(h C.longlong, i, delta C.int) {
	if in := get(h); in != nil {
		in.command(func() { in.eng.ScrollLinesPane(int(i), int(delta)) })
	}
}

// GoviPaneSetTop scrolls pane i so line top is first visible, clamped into the
// buffer (scroller thumb drags position absolutely).
//
//export GoviPaneSetTop
func GoviPaneSetTop(h C.longlong, i C.int, top C.longlong) {
	if in := get(h); in != nil {
		in.command(func() { in.eng.SetPaneTop(int(i), int64(top)) })
	}
}

// GoviPaneAt hit-tests grid cell (x, y) against the pane layout, returning the
// pane index and writing the region into *region: 0 none (ex transcript or
// outside every pane), 1 text area, 2 status row, 3 vertical divider column.
//
//export GoviPaneAt
func GoviPaneAt(h C.longlong, x, y C.int, region *C.int) (out C.int) {
	defer recoverQuery("GoviPaneAt", func() {
		out = 0
		if region != nil {
			*region = C.int(grid.PaneNone)
		}
	})
	in := get(h)
	if in == nil || !in.beginQuery() {
		*region = C.int(grid.PaneNone)
		return 0
	}
	defer in.end()
	in.mu.Lock()
	cols := in.cols
	in.mu.Unlock()
	idx := 0
	in.eng.WithView(func(v engine.View) {
		i, r := grid.PaneAt(v, cols, int(x), int(y))
		idx = i
		*region = C.int(r)
	})
	return C.int(idx)
}

// GoviPaneBelow returns the index of the pane a drag of pane i's status-row
// divider resizes against (the full-border pane directly below), or -1 when
// that status row is not a draggable divider.
//
//export GoviPaneBelow
func GoviPaneBelow(h C.longlong, i C.int) (out C.int) {
	defer recoverQuery("GoviPaneBelow", func() { out = -1 })
	in := get(h)
	if in == nil || !in.beginQuery() {
		return -1
	}
	defer in.end()
	idx := -1
	in.eng.WithView(func(v engine.View) { idx = grid.PaneBelow(v, int(i)) })
	return C.int(idx)
}

// GoviPaneRight returns the index of the pane a drag of pane i's divider
// column resizes against (the full-border pane directly to its right), or -1.
//
//export GoviPaneRight
func GoviPaneRight(h C.longlong, i C.int) (out C.int) {
	defer recoverQuery("GoviPaneRight", func() { out = -1 })
	in := get(h)
	if in == nil || !in.beginQuery() {
		return -1
	}
	defer in.end()
	idx := -1
	in.eng.WithView(func(v engine.View) { idx = grid.PaneRight(v, int(i)) })
	return C.int(idx)
}

// GoviPaneFocus makes pane i the active screen (click-to-focus).
//
//export GoviPaneFocus
func GoviPaneFocus(h C.longlong, i C.int) {
	if in := get(h); in != nil {
		in.command(func() { in.eng.FocusPane(int(i)) })
	}
}

// GoviDragDividerRows moves the divider below pane i by delta rows (positive =
// down, growing pane i); clamped at the panes' minimum heights.
//
//export GoviDragDividerRows
func GoviDragDividerRows(h C.longlong, i, delta C.int) {
	if in := get(h); in != nil {
		in.command(func() { in.eng.DragDividerRows(int(i), int(delta)) })
	}
}

// GoviDragDividerCols moves the divider column right of pane i by delta
// columns (positive = right, growing pane i); clamped at the panes' minimum
// widths.
//
//export GoviDragDividerCols
func GoviDragDividerCols(h C.longlong, i, delta C.int) {
	if in := get(h); in != nil {
		in.command(func() { in.eng.DragDividerCols(int(i), int(delta)) })
	}
}

// GoviMoveCursor positions the cursor caret (click-to-position).
//
//export GoviMoveCursor
func GoviMoveCursor(h C.longlong, line C.longlong, col C.int) {
	if in := get(h); in != nil {
		in.command(func() { in.eng.MoveCursorTo(int64(line), int(col)) })
	}
}

// GoviRangeText returns the text in the caret range [a, b) (malloc'd; caller
// frees). Backs copy/cut.
//
//export GoviRangeText
func GoviRangeText(h C.longlong, l1 C.longlong, c1 C.int, l2 C.longlong, c2 C.int) (out *C.char) {
	defer recoverQuery("GoviRangeText", func() { out = C.CString("") })
	if in := get(h); in != nil {
		return C.CString(query(in, "", func() string { return in.eng.RangeText(pos(l1, c1), pos(l2, c2)) }))
	}
	return C.CString("")
}

// GoviDeleteRange deletes the caret range [a, b). Backs cut and
// delete-over-selection.
//
//export GoviDeleteRange
func GoviDeleteRange(h C.longlong, l1 C.longlong, c1 C.int, l2 C.longlong, c2 C.int) {
	if in := get(h); in != nil {
		in.command(func() { in.eng.DeleteRange(pos(l1, c1), pos(l2, c2)) })
	}
}

// GoviReplaceType deletes [a, b) and enters insert mode with text as the first
// run (GUI replace-on-type).
//
//export GoviReplaceType
func GoviReplaceType(h C.longlong, l1 C.longlong, c1 C.int, l2 C.longlong, c2 C.int, text *C.char) {
	if in := get(h); in != nil {
		t := C.GoString(text)
		in.command(func() { in.eng.ReplaceSelectionType(pos(l1, c1), pos(l2, c2), t) })
	}
}

// GoviReplaceText deletes [a, b) and inserts text in command mode (GUI paste
// over a selection).
//
//export GoviReplaceText
func GoviReplaceText(h C.longlong, l1 C.longlong, c1 C.int, l2 C.longlong, c2 C.int, text *C.char) {
	if in := get(h); in != nil {
		t := C.GoString(text)
		in.command(func() { in.eng.ReplaceSelectionText(pos(l1, c1), pos(l2, c2), t) })
	}
}

// GoviEndPos writes the caret at the very end of the buffer (last line, past
// its last rune) into *line/*col. Backs Select All.
//
//export GoviEndPos
func GoviEndPos(h C.longlong, line *C.longlong, col *C.int) {
	defer recoverQuery("GoviEndPos", nil)
	in := get(h)
	if in == nil || !in.beginQuery() {
		return
	}
	defer in.end()
	in.eng.WithView(func(v engine.View) {
		last := v.LineCount()
		*line, *col = C.longlong(last), C.int(len(v.Line(last).Text))
	})
}

// GoviModeLabel returns the active screen's showmode label ("Command",
// "Insert", "Append", "Change", "Replace") for a host mode indicator
// (malloc'd; caller frees).
//
//export GoviModeLabel
func GoviModeLabel(h C.longlong) *C.char {
	if in := get(h); in != nil {
		return C.CString(remembered(in, "modelabel", "", in.eng.ModeLabel))
	}
	return C.CString("")
}

// GoviExActive reports whether the editor is in line-oriented ex (Q) mode, in
// which the window shows a scrolling transcript rather than the buffer.
//
//export GoviExActive
func GoviExActive(h C.longlong) C.int {
	in := get(h)
	if in == nil {
		return 0
	}
	return remembered(in, "ex", C.int(0), func() C.int { return boolToC(in.eng.ExActive()) })
}

// GoviOverlayActive reports whether command output (:!, :viusage, etc.) is shown
// as a full-window overlay.
//
//export GoviOverlayActive
func GoviOverlayActive(h C.longlong) C.int {
	in := get(h)
	if in == nil {
		return 0
	}
	return remembered(in, "overlay", C.int(0), func() C.int {
		var active bool
		in.eng.WithView(func(v engine.View) {
			// Only while it waits at a continue prompt: output left under
			// the colon line does not take over the window.
			active = v.PendingOutput() != nil && v.PendingOutputPrompt() != ""
		})
		return boolToC(active)
	})
}

// GoviTopLine returns the first visible buffer line (the viewport top).
//
//export GoviTopLine
func GoviTopLine(h C.longlong) C.longlong {
	in := get(h)
	if in == nil {
		return 1
	}
	return remembered(in, "top", C.longlong(1), func() C.longlong {
		var top int64 = 1
		in.eng.WithView(func(v engine.View) { top = v.Viewport().Top })
		return C.longlong(top)
	})
}

// GoviLineCount returns the number of buffer lines.
//
//export GoviLineCount
func GoviLineCount(h C.longlong) C.longlong {
	in := get(h)
	if in == nil {
		return 0
	}
	return remembered(in, "lines", C.longlong(0), func() C.longlong {
		var n int64
		in.eng.WithView(func(v engine.View) { n = v.LineCount() })
		return C.longlong(n)
	})
}

// GoviLineText returns the text of buffer line `line` (malloc'd; caller frees).
// Backs spell checking, which works on whole logical lines.
//
//export GoviLineText
func GoviLineText(h C.longlong, line C.longlong) (out *C.char) {
	defer recoverQuery("GoviLineText", func() { out = C.CString("") })
	in := get(h)
	if in == nil || !in.beginQuery() {
		return C.CString("")
	}
	defer in.end()
	text := ""
	in.eng.WithView(func(v engine.View) {
		if line >= 1 && int64(line) <= v.LineCount() {
			text = string(v.Line(int64(line)).Text)
		}
	})
	return C.CString(text)
}

// GoviPosToCell maps a buffer caret (line, col) to its screen cell, writing the
// cell into *x/*y and 1/0 into *visible. The inverse of GoviCellToPos; backs
// anchoring spelling underlines to buffer positions.
//
//export GoviPosToCell
func GoviPosToCell(h C.longlong, line C.longlong, col C.int, x *C.int, y *C.int, visible *C.int) {
	defer recoverQuery("GoviPosToCell", nil)
	in := get(h)
	if in == nil || !in.beginQuery() {
		return
	}
	defer in.end()
	in.eng.WithView(func(v engine.View) {
		cx, cy, ok := grid.CellOfActive(v, engine.Pos{Line: int64(line), Col: int(col)})
		*x, *y = C.int(cx), C.int(cy)
		*visible = boolToC(ok)
	})
}

// GoviCursorX / GoviCursorY / GoviCursorVisible expose the cursor cell.
//
//export GoviCursorX
func GoviCursorX(h C.longlong) C.int {
	if in := get(h); in != nil {
		in.mu.Lock()
		defer in.mu.Unlock()
		if in.gridOK {
			return C.int(in.gr.CursorX)
		}
	}
	return 0
}

//export GoviCursorY
func GoviCursorY(h C.longlong) C.int {
	if in := get(h); in != nil {
		in.mu.Lock()
		defer in.mu.Unlock()
		if in.gridOK {
			return C.int(in.gr.CursorY)
		}
	}
	return 0
}

//export GoviCursorVisible
func GoviCursorVisible(h C.longlong) C.int {
	in := get(h)
	if in == nil {
		return 0
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	return boolToC(in.gridOK && in.gr.CursorVisible)
}

// GoviFree frees a string returned by this library.
//
//export GoviFree
func GoviFree(p *C.char) { C.free(unsafe.Pointer(p)) }

func pos(l C.longlong, c C.int) engine.Pos { return engine.Pos{Line: int64(l), Col: int(c)} }

func boolToC(b bool) C.int {
	if b {
		return 1
	}
	return 0
}

func cString(p *C.char) string {
	if p == nil {
		return ""
	}
	return C.GoString(p)
}
