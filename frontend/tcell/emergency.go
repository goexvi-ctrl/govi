package tcell

import (
	"os"
	"sync"

	"golang.org/x/term"
)

// The emergency restore puts the terminal back the way govi found it -- its
// modes, the normal screen buffer, a visible cursor -- when govi dies while
// the full-screen display has the terminal in raw mode:
//
//   - A panic in the main goroutine needs nothing here: it runs run()'s
//     deferred Frontend.Close, which finalizes tcell, before the runtime
//     prints the panic and its stack trace.
//   - A panic in any other goroutine runs only that goroutine's defers, so
//     every goroutine the frontend starts defers restoreOnPanic.
//   - A fatal signal sent from outside (kill -SEGV, -BUS, ...) is caught
//     with os/signal (installEmergencyHandlers), which restores the
//     terminal and exits 128+signal, as a C handler did before.  SIGXFSZ
//     is left to the runtime, which ignores it (see fatalSignals).
//
// A SIGSEGV, SIGBUS or SIGFPE that govi's own code causes (a nil pointer, a
// divide by zero) stays with the Go runtime, which turns it into a panic:
// os/signal does not see those, so recover, defers and the stack trace all
// work.
var emergency struct {
	mu    sync.Mutex
	tty   *os.File    // the terminal, kept open for the restore
	state *term.State // its modes before the screen started
	stop  chan struct{}
}

// saveEmergencyTermios records the terminal's modes before tcell sets it
// raw. The terminal is /dev/tty, the one tcell uses.
func saveEmergencyTermios() {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return
	}
	if !saveEmergencyTermiosFrom(tty) {
		tty.Close()
	}
}

// saveEmergencyTermiosFrom records tty's modes; it takes tty, which it
// closes when the restore is disarmed. It reports false, keeping nothing,
// when tty is not a terminal or modes are already saved.
func saveEmergencyTermiosFrom(tty *os.File) bool {
	emergency.mu.Lock()
	defer emergency.mu.Unlock()
	if emergency.state != nil {
		return false
	}
	st, err := term.GetState(int(tty.Fd()))
	if err != nil {
		return false
	}
	emergency.tty, emergency.state = tty, st
	return true
}

// emergencyRestore puts the saved modes back and leaves the alternate
// screen. It may run on any goroutine, and more than once; it does nothing
// when no modes are saved or the screen has been closed normally.
func emergencyRestore() {
	emergency.mu.Lock()
	defer emergency.mu.Unlock()
	if emergency.state == nil {
		return
	}
	_ = term.Restore(int(emergency.tty.Fd()), emergency.state)
	currentFlash.end()
	if titleSet.Load() {
		_, _ = emergency.tty.WriteString(popTitle)
	}
	_, _ = emergency.tty.WriteString("\x1b[?1049l\x1b[?25h\x1b[0m\r\n")
}

// disarmEmergency ends the emergency restore once the screen has been
// finalized normally (Frontend.Close).
func disarmEmergency() {
	emergency.mu.Lock()
	defer emergency.mu.Unlock()
	if emergency.stop != nil {
		close(emergency.stop)
		emergency.stop = nil
	}
	if emergency.tty != nil {
		emergency.tty.Close()
	}
	emergency.tty, emergency.state = nil, nil
}

// restoreOnPanic is deferred first thing in each goroutine the frontend
// starts. On a panic it restores the terminal and panics again with the same
// value, so the program still dies with the panic's message and stack trace.
func restoreOnPanic() {
	if r := recover(); r != nil {
		emergencyRestore()
		panic(r)
	}
}
