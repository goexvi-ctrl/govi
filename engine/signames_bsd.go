//go:build darwin || dragonfly || freebsd || netbsd || openbsd

package engine

import "syscall"

// The BSD signals in nvi's sigs[] table (ex/ex_shell.c).
func init() {
	sigNames[syscall.SIGEMT] = "EMT trap"
	sigNames[syscall.SIGINFO] = "Information request"
}
