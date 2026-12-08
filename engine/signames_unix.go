//go:build unix

package engine

import "syscall"

// sigNames are nvi's signal descriptions (ex/ex_shell.c sigs[]) for the
// signals every Unix has. Where two names share a number (SIGIOT and
// SIGABRT), sigmsg takes the first in nvi's table, which is the one here.
var sigNames = map[syscall.Signal]string{
	syscall.SIGABRT:   "Abort trap",
	syscall.SIGALRM:   "Alarm clock",
	syscall.SIGBUS:    "Bus error",
	syscall.SIGCHLD:   "Child exited",
	syscall.SIGCONT:   "Continued",
	syscall.SIGFPE:    "Floating point exception",
	syscall.SIGHUP:    "Hangup",
	syscall.SIGILL:    "Illegal instruction",
	syscall.SIGINT:    "Interrupt",
	syscall.SIGIO:     "I/O possible",
	syscall.SIGKILL:   "Killed",
	syscall.SIGPIPE:   "Broken pipe",
	syscall.SIGPROF:   "Profiling timer expired",
	syscall.SIGQUIT:   "Quit",
	syscall.SIGSEGV:   "Segmentation fault",
	syscall.SIGSTOP:   "Suspended (signal)",
	syscall.SIGSYS:    "Bad system call",
	syscall.SIGTERM:   "Terminated",
	syscall.SIGTRAP:   "Trace/BPT trap",
	syscall.SIGTSTP:   "Suspended",
	syscall.SIGTTIN:   "Stopped (tty input)",
	syscall.SIGTTOU:   "Stopped (tty output)",
	syscall.SIGURG:    "Urgent I/O condition",
	syscall.SIGUSR1:   "User defined signal 1",
	syscall.SIGUSR2:   "User defined signal 2",
	syscall.SIGVTALRM: "Virtual timer expired",
	syscall.SIGWINCH:  "Window size changes",
	syscall.SIGXCPU:   "Cputime limit exceeded",
	syscall.SIGXFSZ:   "Filesize limit exceeded",
}
