//go:build unix

package tcell

import (
	"fmt"
	"os"
	"os/signal"
	"time"

	"govi/engine"
)

func (f *Frontend) installSignals() chan os.Signal {
	if f.term != nil {
		return f.term.signals
	}
	ch := make(chan os.Signal, 8)
	signal.Notify(ch, engine.CatchableSignals...)
	return ch
}

func signalStop(ch chan os.Signal) {
	if ch != nil {
		signal.Stop(ch)
	}
}

// handleSignal processes one trapped signal. It returns true when the editor
// should exit (after restoring the terminal and printing any exit message).
func (f *Frontend) handleSignal(sig os.Signal) (exit bool) {
	if f.eng == nil {
		return true
	}
	info := f.eng.OnSignal(sig)
	switch info.Action {
	case engine.SigActFatal:
		f.shutdown(info.Message)
		return true
	case engine.SigActBackslash:
		if f.eng.ShouldQuit() {
			f.shutdown("")
			return true
		}
	}
	return false
}

// closeTimeout is how long the screen gets to shut down before govi exits
// without it, and closeExit how it exits; tests replace them.
var (
	closeTimeout = 3 * time.Second
	closeExit    = os.Exit
)

// shutdown restores the terminal to cooked mode and prints a signal exit message.
//
// Closing the screen waits for tcell's goroutines, so one that never ends
// would keep govi running with its terminal gone: a loop in tcell's input
// decoding once did, and neither SIGHUP nor SIGTERM ended it. The text has
// been preserved by now (Engine.OnSignal), so after closeTimeout the terminal
// is restored directly and govi exits.
func (f *Frontend) shutdown(msg string) {
	if f.eng != nil {
		if m := f.eng.ExitMessage(); m != "" {
			msg = m
		}
		_ = f.eng.Close()
	}
	if f.term == nil {
		stuck := time.AfterFunc(closeTimeout, func() {
			emergencyRestore()
			if msg != "" {
				fmt.Fprintln(os.Stderr, msg)
			}
			closeExit(1)
		})
		defer stuck.Stop()
	}
	f.Close()
	if msg != "" {
		fmt.Fprintln(f.term.errOut(), msg)
	}
}
