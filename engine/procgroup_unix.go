//go:build unix

package engine

import (
	"os"
	"os/exec"
	"sync"
	"syscall"
)

// A ^C must stop an external command whole -- the shell and every utility it
// started -- and not the shell alone (D445). nvi gets this from its terminal:
// its raw mode keeps ISIG, so a ^C is a SIGINT to the terminal's foreground
// process group, which the utility and its children share with nvi. govi's
// raw mode reads ^C as a key, so govi sends the signals itself, in one of two
// ways:
//
//   - Where the editor has a terminal, the command stays in the editor's
//     process group, the terminal's foreground one, as in nvi, so that it can
//     still use the terminal: `:w !sudo tee %` reads a password from
//     /dev/tty, which a process outside the foreground group cannot (it is
//     stopped, SIGTTIN). A ^C is sent to the shell and to each process
//     descended from it (procParents), found when the ^C comes.
//   - With no terminal (GoVi.app), the command is put in a process group of
//     its own (ownGroup), and a ^C goes to the group.
//
// A pty command (bangcapture) leads a session of its own (pty.Start sets
// Setsid), and a ^C goes to its group too. The commands given the terminal
// itself (:sh, a :! run on the terminal) are not run through here: the ^C
// typed there is a signal that reaches them directly.
//
// Where the terminal's own ^C is a signal -- ex mode, a startup command, a
// vi filter holding the terminal (TermHolder, D459) -- the command in the
// editor's group has had that SIGINT, and is not sent another
// (Engine.InterruptSignal); what is left after cmdKillDelay is still killed.

// ttyShared reports whether the editor has a controlling terminal that the
// commands it runs may use. A test may replace it.
var ttyShared = sync.OnceValue(func() bool {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false
	}
	f.Close()
	return true
})

// ownGroup prepares c, a command whose standard streams are pipes (a filter,
// :w !, :r !, a captured :!, a file-name expansion), to be stopped whole on a
// ^C: with no terminal to share it gets a process group of its own.
func ownGroup(c *exec.Cmd) {
	if ttyShared() {
		return
	}
	if c.SysProcAttr == nil {
		c.SysProcAttr = &syscall.SysProcAttr{}
	}
	c.SysProcAttr.Setpgid = true
}

// newGroup prepares c to run in a process group of its own, out of reach of
// the terminal's signals: a process that serves the editor in the background.
func newGroup(c *exec.Cmd) {
	if c.SysProcAttr == nil {
		c.SysProcAttr = &syscall.SysProcAttr{}
	}
	c.SysProcAttr.Setpgid = true
}

// cmdGroup returns the process group the started command c leads: its own
// when it was started with ownGroup, or as a session leader (a pty: Setsid).
func cmdGroup(c *exec.Cmd) (int, bool) {
	if c.Process == nil || c.SysProcAttr == nil {
		return 0, false
	}
	if a := c.SysProcAttr; a.Setpgid && a.Pgid == 0 || a.Setsid {
		return c.Process.Pid, true
	}
	return 0, false
}

// interruptCmd sends the started command c the SIGINT nvi's terminal sends
// its foreground process group: to c's own group, or else to c and each of
// its descendants. It returns kill, which kills what is left of them, stopped
// processes too. sendSig false means the terminal has sent its own SIGINT
// (Engine.InterruptSignal): a command in the editor's group has had it, and
// gets no second one; one in a group of its own still does.
func interruptCmd(c *exec.Cmd, sendSig bool) (kill func()) {
	if c.Process == nil {
		return func() {}
	}
	if pg, ok := cmdGroup(c); ok {
		_ = syscall.Kill(-pg, syscall.SIGINT)
		return func() { _ = syscall.Kill(-pg, syscall.SIGKILL) }
	}
	shell := c.Process.Pid
	pids := descendants(shell)
	if sendSig {
		_ = c.Process.Signal(syscall.SIGINT)
		for _, p := range pids {
			_ = syscall.Kill(p, syscall.SIGINT)
		}
	}
	return func() {
		// What the shell started since, while it is still there; once it
		// is gone its children are no longer found under it, but those
		// found at the ^C still are.
		more := descendants(shell)
		_ = c.Process.Kill() // safe once c has been waited for
		for _, p := range append(pids, more...) {
			_ = syscall.Kill(p, syscall.SIGKILL)
		}
	}
}

// descendants returns the processes descended from pid, children first.
func descendants(pid int) []int {
	parents, err := procParents()
	if err != nil {
		return nil
	}
	children := make(map[int][]int)
	for p, pp := range parents {
		if p != pp {
			children[pp] = append(children[pp], p)
		}
	}
	var out []int
	seen := map[int]bool{pid: true}
	queue := []int{pid}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		for _, ch := range children[p] {
			if !seen[ch] {
				seen[ch] = true
				out = append(out, ch)
				queue = append(queue, ch)
			}
		}
	}
	return out
}
