//go:build unix

package tcell

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

// fatalSignals are the signals whose default action ends the program that
// the emergency restore catches when they come from outside govi. The names
// are the ones nvi's ex_shell.c gives them.
//
// SIGXFSZ is not caught: the Go runtime ignores it, so a write past the file
// size limit fails with EFBIG and :w reports it ("File too large") with the
// old file kept, as nvi does when SIGXFSZ is ignored (D406).
var fatalSignals = map[syscall.Signal]string{
	syscall.SIGSEGV: "Segmentation fault",
	syscall.SIGBUS:  "Bus error",
	syscall.SIGFPE:  "Floating point exception",
	syscall.SIGILL:  "Illegal instruction",
	syscall.SIGABRT: "Abort trap",
	syscall.SIGSYS:  "Bad system call",
	syscall.SIGXCPU: "Cputime limit exceeded",
}

// installEmergencyHandlers catches the fatal signals sent to govi (see
// emergency.go) until disarmEmergency. Only signals that come from outside
// reach os/signal: a fault in govi's own code is still the Go runtime's
// panic.
func installEmergencyHandlers() {
	emergency.mu.Lock()
	defer emergency.mu.Unlock()
	if emergency.stop != nil {
		return
	}
	stop := make(chan struct{})
	emergency.stop = stop
	ch := make(chan os.Signal, 1)
	sigs := make([]os.Signal, 0, len(fatalSignals))
	for s := range fatalSignals {
		sigs = append(sigs, s)
	}
	signal.Notify(ch, sigs...)
	go func() {
		defer signal.Stop(ch)
		select {
		case sig := <-ch:
			emergencyRestore()
			s := sig.(syscall.Signal)
			fmt.Fprintln(os.Stderr, fatalSignals[s])
			os.Exit(128 + int(s))
		case <-stop:
		}
	}()
}
