package engine

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode"

	"govi/engine/buffer"
)

// Shell filtering: the ! operator (and :range!cmd) pipe a range of lines through
// a shell command, replacing them with its output; :!cmd runs a command without
// filtering. This corresponds to nvi's ex/ex_bang.c and filter handling.

// ShellCommand runs "shell -c cmd" with the shell's base name as its argv[0]
// ($0), as nvi's execl(shell, basename, "-c", cmd, NULL) does (ex_shell.c
// ex_exec_proc, ex_filter.c, ex_argv.c argv_sexp): ":!echo $0" prints "sh".
func ShellCommand(shell, cmd string) *exec.Cmd {
	c := exec.Command(shell, "-c", cmd)
	c.Args[0] = filepath.Base(shell)
	return c
}

func (e *Engine) shellProg() string {
	if sh := e.scr.opts.Str("shell"); sh != "" {
		return sh
	}
	return "/bin/sh"
}

// runShellCmd runs cmd via the shell option, feeding input on stdin. It returns
// combined stdout and stderr, matching nvi's filter pipes (ex_filter.c dup2's
// both to the utility output pipe). cols and rows set COLUMNS/LINES so utilities
// such as ls format multi-column output when stdout is not a tty.
func (e *Engine) runShellCmd(cmd, input string, cols, rows int) (string, error) {
	if e.cmdRunner != nil {
		return e.runViaRunner(cmd, input, cols, rows)
	}
	var in io.Reader
	if input != "" {
		in = strings.NewReader(input)
	}
	var buf bytes.Buffer
	return e.runShellTo(&buf, buf.String, cmd, in, cols, rows)
}

// runShellLines is runShellCmd for the commands whose output goes into the
// buffer, and is returned as lines. input may be nil.
func (e *Engine) runShellLines(cmd string, input *buffer.Bytes, cols, rows int) ([]buffer.Image, error) {
	if e.cmdRunner != nil {
		text := ""
		if input != nil {
			text = input.String()
		}
		out, err := e.runViaRunner(cmd, text, cols, rows)
		if errors.Is(err, errInterrupted) {
			return nil, err
		}
		return splitOutputLines(out), err
	}
	var in io.Reader
	if input != nil {
		in = input
	}
	var w buffer.LineWriter
	_, err := e.runShellTo(&w, func() string { return "" }, cmd, in, cols, rows)
	if errors.Is(err, errInterrupted) {
		return nil, err // the command may still be writing to w
	}
	lines, _ := w.Lines()
	return lines, err
}

// runShellTo runs cmd with its output going to w. When it has ended,
// output is called for what runShellTo returns.
func (e *Engine) runShellTo(w io.Writer, output func() string, cmd string, input io.Reader, cols, rows int) (string, error) {
	e.flushStartupOut()
	shell := e.shellProg()
	c := ShellCommand(shell, cmd)
	c.Dir = e.commandDir()
	c.Env = shellEnv(cols, rows)
	c.Stdin = input
	ownGroup(c) // so that a ^C stops the utilities it starts too (D445)
	// Split CombinedOutput into Start + Wait so the process exists (c.Process set)
	// before we begin selecting on the interrupt: a ^C then reliably kills it.
	c.Stdout = w
	c.Stderr = w
	_, release := e.holdTerminal()
	defer release()
	if err := c.Start(); err != nil {
		return "", err
	}
	// The output is read only inside finish, after Wait returns (which waits
	// for the output copiers), so there is no race with the child's writes.
	return e.awaitCmd(c, func() (string, error) {
		err := c.Wait()
		return output(), err
	})
}

// runShellStdout runs cmd through the shell and returns only its standard output.
// Used for filename expansion (nvi argv_sexp), which discards standard error so
// that an unmatched pattern's diagnostics don't leak into the expanded names.
func (e *Engine) runShellStdout(cmd string) (string, error) {
	if e.cmdRunner != nil {
		stdout, _, err := e.runInProcess(cmd, "", e.bangCols(), e.bangRows())
		if errors.Is(err, errInterrupted) {
			return "", interruptedWith(stdout, &exitStatusError{128 + int(syscall.SIGINT)})
		}
		return stdout, err
	}
	shell := e.shellProg()
	c := ShellCommand(shell, cmd)
	c.Dir = e.commandDir()
	c.Env = shellEnv(e.bangCols(), e.bangRows())
	ownGroup(c)
	// Interruptible, as nvi's argv_sexp is: a ^C there is a SIGINT to the
	// shell (D446). Standard error goes nowhere (c.Stderr is nil); standard
	// input is the terminal, as nvi's shell inherits it, when the host
	// holds it for the command (D459).
	var buf bytes.Buffer
	c.Stdout = &buf
	tty, release := e.holdTerminal()
	defer release()
	if tty != nil {
		c.Stdin = tty
	}
	if err := c.Start(); err != nil {
		return "", err
	}
	return e.awaitCmd(c, func() (string, error) {
		err := c.Wait()
		return buf.String(), err
	})
}

// holdTerminal has the host stop reading the terminal while a command run
// through pipes may read it, in vi (TermHolder, D459). In ex mode, at a
// startup command and at the terminal's continue prompt the terminal is
// not being read already; a script (exSilent) and an in-process runner have
// none to give. It returns the terminal for a standard input, or nil, and
// the release to call when the command has ended.
func (e *Engine) holdTerminal() (*os.File, func()) {
	h, ok := e.host.(TermHolder)
	if !ok || e.cmdRunner != nil || e.exSilent || e.startup || e.scr.mode == ModeExText {
		return nil, func() {}
	}
	return h.TermHold()
}

// intrMessages reports whether an interrupted utility's end is reported,
// as nvi's proc_wait does: in ex mode and at a startup command. vi drops
// the messages a command gives while the interrupt is set (vi/vs_msg.c),
// leaving only "Interrupted" (D458).
func (e *Engine) intrMessages() bool {
	return e.scr.mode == ModeExText || e.startup
}

// reportIntr reports, with nvi proc_wait's message, how the utility cmd that
// a ^C stopped (err, from awaitCmd or a terminal run) ended, in ex mode
// (intrMessages): "<cmd>: received signal: Interrupt" when the signal killed
// it, or its exit status. It returns what the utility wrote.
func (e *Engine) reportIntr(cmd string, err error) string {
	if !e.intrMessages() {
		return ""
	}
	out, werr, ok := intrResult(err)
	if ok && utilityFailed(werr) {
		e.bangError(cmd, werr)
	}
	return out
}

func shellEnv(cols, rows int) []string {
	env := os.Environ()
	if cols < 1 {
		cols = 80
	}
	if rows < 1 {
		rows = 24
	}
	env = setEnvVar(env, "COLUMNS", fmt.Sprintf("%d", cols))
	env = setEnvVar(env, "LINES", fmt.Sprintf("%d", rows))
	return env
}

func setEnvVar(env []string, key, val string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	found := false
	for _, e := range env {
		if strings.HasPrefix(e, prefix) {
			out = append(out, prefix+val)
			found = true
		} else {
			out = append(out, e)
		}
	}
	if !found {
		out = append(out, prefix+val)
	}
	return out
}

// expandShellNames performs nvi's argv_fexp filename substitution: an unescaped
// '%' becomes the current file name and '#' the alternate file name
// (ex/ex_argv.c). A backslash escapes either to its literal (the backslash is
// removed). It errors when '%'/'#' has no file to substitute. The same
// substitution applies to shell command strings and to file-name arguments of
// commands like :e, :w and :r.
func (e *Engine) expandShellNames(cmd string) (string, error) {
	var b strings.Builder
	r := []rune(cmd)
	for i := 0; i < len(r); i++ {
		switch r[i] {
		case '\\':
			// nvi argv_fexp strips a backslash before '%', '#' or '!' whether
			// or not the character would have expanded in this context.
			if i+1 < len(r) && (r[i+1] == '%' || r[i+1] == '#' || r[i+1] == '!') {
				b.WriteRune(r[i+1])
				i++
				continue
			}
			b.WriteRune('\\')
		case '%':
			if e.scr.name == "" {
				return "", fmt.Errorf("No filename to substitute for %%")
			}
			b.WriteString(e.scr.name)
		case '#':
			if e.scr.altFile == "" {
				return "", fmt.Errorf("No filename to substitute for #")
			}
			b.WriteString(e.scr.altFile)
		default:
			b.WriteRune(r[i])
		}
	}
	return b.String(), nil
}

// noShellMsg is nvi's refusal of a command that needs the shell option when
// it is empty (common/options.c opts_empty, "305|No %s edit option
// specified"): :sh, :!, the filters, :r !, :w ! (D365).
const noShellMsg = "No shell edit option specified"

// noShell reports whether the shell option is empty, which nvi takes as
// "there is no shell": the commands that run one refuse (noShellMsg), and
// file names are not expanded through it (argv_exp2).
func (e *Engine) noShell() bool {
	return e.scr.opts.Str("shell") == ""
}

// exShell implements :sh[ell]: run an interactive shell, "<shell> -i" (nvi
// ex/ex_shell.c). nvi runs it as it runs a :! command (ex_exec_proc), so in
// the terminal it goes on the terminal's normal screen, after a newline, and
// a shell that fails is reported there with proc_wait's message, "/bin/sh
// -i: exited with status N" (runShellTerminal); the editor then goes back
// with no continue prompt (SC_EX_WAIT_NO). A host that runs the shell its own
// way (ShellRunner: ex batch mode, GoVi.app) reports the failure as the
// command's error.
func (e *Engine) exShell(*exCmd) error {
	if e.scr.opts.Bool("secure") {
		return fmt.Errorf("The shell command is not supported when the secure edit option is set")
	}
	if e.noShell() {
		return errors.New(noShellMsg)
	}
	shell := e.scr.opts.Str("shell")
	cmd := shell + " -i" // nvi: "XXX Assumes all shells use -i."
	e.exWaitNo = true
	if tr, ok := e.shellTerminal(); ok {
		return e.runShellTerminal(tr, shell, cmd)
	}
	runner, ok := e.host.(ShellRunner)
	if !ok {
		return fmt.Errorf("Shell not available")
	}
	if tr, ok := e.host.(TerminalRunner); ok {
		if e.termOut {
			e.termNewline(tr) // typed at the terminal prompt: below its ':' line
		} else if e.startup {
			e.flushStartupOut()
			tr.StartupWrite([]ExLine{{}}) // as in runShellTerminal
		}
	}
	// Startup and batch :sh do not take shellTerminal (no screen of their
	// own). -c does, and runShellTerminal sets Cmd.Dir. Pass the same
	// directory here, or this child inherits the launch directory (D447).
	e.flushExOut()
	e.ensureCwd()
	if err := runner.RunShell(shell, e.commandDir(), e.ExActive()); err != nil {
		if !launchFailed(err) && !utilityFailed(err) {
			return err // the host's own refusal
		}
		return errors.New(strings.Join(shellFailMsgs(shell, cmd, err), "\n"))
	}
	return nil
}

// shellTerminal returns the host's TerminalRunner when :sh is to run on the
// terminal, as nvi's ex_exec_proc runs it: in vi and in ex line mode, but not
// during startup or in a batch script, which have no terminal of their own.
// Those call ShellRunner, which has to be told e.cwd: :cd records the
// directory on the engine and does not chdir (nvi's ex_cd.c does, so every
// child of nvi inherits it). -c is not startup, so it comes through here and
// runShellTerminal sets the directory; an EXINIT :sh does not (D447).
func (e *Engine) shellTerminal() (TerminalRunner, bool) {
	tr, ok := e.host.(TerminalRunner)
	if !ok || e.startup || e.exSilent || e.cmdRunner != nil {
		return nil, false
	}
	if e.scr.mode == ModeExText && !e.exLineMode {
		return nil, false
	}
	return tr, true
}

// runShellTerminal runs cmd, the interactive shell, with the terminal as its
// standard input, output and error (nvi ex_exec_proc). nvi writes a newline
// first unless the terminal has been written on already (need_newline is
// !SC_SCR_EXWROTE): from the vi screen and in ex mode it has not -- ex mode
// never sets the flag, so ":sh" there is followed by a blank row (D367) --
// at the continue prompt of a :! run on the terminal it has. A shell that
// fails is reported on the terminal, in standout, by proc_wait: in vi that
// is the normal screen, and the command fails with no message on the status
// row (D363). In ex mode the message is the command's error, which the line
// host writes the same way.
func (e *Engine) runShellTerminal(tr TerminalRunner, shell, cmd string) error {
	left := false
	switch {
	case e.inStartupCmd:
		// nvi's newline is output like any other: on the terminal's
		// last row, and the host waits for Enter afterwards (D631).
		e.flushStartupOut()
		tr.StartupWrite([]ExLine{{}})
	case e.scr.mode == ModeExText:
		for i, l := range e.exOut {
			e.termWriteMsg(tr, l, e.exOutKind(i))
		}
		e.exOut, e.exOutInv = nil, nil
		tr.TermWrite("\n")
	case !e.termOut:
		if err := tr.TermLeave(); err != nil {
			return err
		}
		left = true
		tr.TermWrite("\n")
	default:
		e.termNewline(tr) // typed at the terminal prompt: below its ':' line
	}
	c := ShellCommand(shell, cmd)
	c.Dir = e.commandDir()
	// A ^C typed to the shell is the shell's: nvi's proc_wait waits on,
	// "ignoring interruptions".
	interrupted, err := tr.TermRun(c)
	if interrupted {
		err = nil // as before D458: no message for a shell the ^C ended
	}
	var msgs []string
	if err != nil {
		msgs = shellFailMsgs(shell, cmd, err)
	}
	if e.scr.mode == ModeExText {
		if msgs != nil {
			return errors.New(strings.Join(msgs, "\n"))
		}
		return nil
	}
	for _, m := range msgs {
		e.termWriteMsg(tr, e.placeMsg(m), MsgError)
	}
	if left {
		tr.TermReturn()
	}
	if msgs != nil {
		return errQuiet // reported on the terminal; the command failed
	}
	return nil
}

// launchFailed reports whether err means the shell could not be started:
// nvi's child then reports execl's failure and exits 127 (ex_exec_proc).
func launchFailed(err error) bool {
	var pe *fs.PathError
	return errors.As(err, &pe) && pe.Op == "fork/exec"
}

// shellFailMsgs are nvi's messages for a utility run through the shell that
// failed: proc_wait's "<cmd>: exited with status N" or "received signal";
// a shell that could not be run at all is reported first by the child,
// "Error: execl: <shell>: <strerror>", and then exits 127 (ex_exec_proc,
// D364). A message written directly, not returned as the command's error,
// takes the script's place (placeMsg).
func shellFailMsgs(shell, cmd string, err error) []string {
	if launchFailed(err) {
		return []string{
			fileSysErr("execl: "+shell, err).Error(),
			bangErrorMsg(cmd, &exitStatusError{127}),
		}
	}
	return []string{bangErrorMsg(cmd, err)}
}

// placeMsg puts the script's place (msgWhere, "script, N: ") in front of an
// error message the engine writes itself, as nvi's msgq does: after the
// "Error: " of a system error (M_SYSERR).
func (e *Engine) placeMsg(m string) string {
	if rest, ok := strings.CutPrefix(m, "Error: "); ok {
		return "Error: " + e.msgWhere() + rest
	}
	return e.msgWhere() + m
}

// expandBang performs the bang-argument expansion nvi's argv_fexp does with
// is_bang set (ex/ex_argv.c): an unescaped '!' becomes the previous bang
// command, '%' the current and '#' the alternate file name. It reports whether
// the text was changed by expansion, which callers redisplay (nvi E_MODIFY).
func (e *Engine) expandBang(cmd string) (string, bool, error) {
	var b strings.Builder
	modified := false
	r := []rune(cmd)
	for i := 0; i < len(r); i++ {
		switch r[i] {
		case '\\':
			if i+1 < len(r) && (r[i+1] == '%' || r[i+1] == '#' || r[i+1] == '!') {
				b.WriteRune(r[i+1])
				i++
				continue
			}
			b.WriteRune('\\')
		case '!':
			if e.lastBang == "" {
				return "", false, fmt.Errorf("No previous command to replace \"!\"")
			}
			b.WriteString(e.lastBang)
			modified = true
		case '%':
			if e.scr.name == "" {
				return "", false, fmt.Errorf("No filename to substitute for %%")
			}
			b.WriteString(e.scr.name)
			modified = true
		case '#':
			if e.scr.altFile == "" {
				return "", false, fmt.Errorf("No filename to substitute for #")
			}
			b.WriteString(e.scr.altFile)
			modified = true
		default:
			b.WriteRune(r[i])
		}
	}
	return b.String(), modified, nil
}

// prepBang expands a :! / vi-! command argument and does the bookkeeping that
// follows in nvi's ex_bang: the expanded text becomes the remembered "last
// bang command", and a command changed by expansion is redisplayed as "!cmd".
func (e *Engine) prepBang(cmd string) (string, error) {
	cmd, modified, err := e.expandBang(cmd)
	if err != nil {
		return "", err
	}
	e.lastBang = cmd
	if modified {
		e.bangEcho("!" + cmd)
	}
	return cmd, nil
}

// bangEcho displays a bang line -- the "!cmd" redisplay of an expanded command
// or ex's closing "!" -- to the ex output/transcript in ex mode, or the message
// line in vi mode (nvi vs_update; later reporting may overwrite it there).
func (e *Engine) bangEcho(s string) {
	if e.silentNow() {
		return
	}
	if e.startup {
		// The startup sources run in ex, before the screen exists: the
		// line goes with the startup messages, and the host asks for
		// Enter before the first screen, as nvi does (D389).
		e.startupOut, e.startupInv = appendMarked(e.startupOut, e.startupInv, s, false)
		return
	}
	if e.scr.mode == ModeExText {
		e.exEcho(s)
		return
	}
	// Not a message: nvi redisplays the expanded command on the colon line
	// (vs_update), so it gets no period (D192, D205).
	e.scr.msg, e.scr.msgKind = s, MsgNone
}

// bangError reports a utility failure the way nvi's proc_wait does: as a
// message, not a command error -- the ! commands never fail once the utility
// has run, so ex's closing "!" and autoprint still happen (nvi ex_bang). A
// shell that could not be run is two messages (shellFailMsgs).
func (e *Engine) bangError(cmd string, err error) {
	e.reportShellFail(shellFailMsgs(e.shellProg(), cmd, err))
}

// filterBangError is bangError for a filter (ex_filter, D413). A shell that
// cannot be started is reported in the filter's order: proc_wait's status
// line, then the child's execl line. :! and :sh keep the order the child
// prints, execl and then the status (D364).
func (e *Engine) filterBangError(cmd string, err error) {
	msgs := shellFailMsgs(e.shellProg(), cmd, err)
	if launchFailed(err) && len(msgs) >= 2 {
		msgs[0], msgs[1] = msgs[1], msgs[0]
	}
	e.reportShellFail(msgs)
}

// reportShellFail shows the shell-failure messages bangError and
// filterBangError build, with the script's place filled in.
func (e *Engine) reportShellFail(msgs []string) {
	for i, m := range msgs {
		msgs[i] = e.placeMsg(m)
	}
	if e.startup {
		// Shown before the first screen (D389).
		for _, m := range msgs {
			e.startupError(m)
		}
		return
	}
	if e.scr.mode == ModeExText {
		for _, m := range msgs {
			e.exEchoMsg(m, MsgError)
		}
		return
	}
	if len(msgs) > 1 {
		e.queueMsg()
		for _, m := range msgs[:len(msgs)-1] {
			e.msgQueue = append(e.msgQueue, queuedMsg{text: m, kind: MsgError})
		}
	}
	e.scr.msg, e.scr.msgKind = msgs[len(msgs)-1], MsgError
}

// bangReport shows err, a failure nvi's ex_bang reports but does not return
// ("The ! commands never return an error"): an autowrite that did not
// happen, or an empty shell option. An M_ERR message gets the script's place
// in front; an M_INFO one is dropped by a silent script (infoFail gives
// errQuiet there).
func (e *Engine) bangReport(err error) {
	if err == nil || err == errQuiet {
		return
	}
	kind := msgKindOf(err)
	msg := err.Error()
	if kind == MsgError {
		msg = e.placeMsg(msg)
	}
	if e.scr.mode == ModeExText {
		if !e.startup {
			e.exEchoMsg(msg, kind)
		}
		return
	}
	e.scr.msg, e.scr.msgKind = msg, kind
}

// bangErrorMsg formats a utility failure with nvi proc_wait's wording,
// truncating a long command to its first 20 characters.
func bangErrorMsg(cmd string, err error) string {
	// Control characters show as vi shows them (msg_print): a line break
	// inside the command is ^J.
	if strings.ContainsFunc(cmd, unicode.IsControl) {
		var b strings.Builder
		for _, r := range cmd {
			b.WriteString(keyDisplay(r))
		}
		cmd = b.String()
	}
	if len(cmd) > 20 {
		cmd = cmd[:20] + " ..."
	}
	if code, ok := exitedNonzero(err); ok {
		return fmt.Sprintf("%s: exited with status %d", cmd, code)
	}
	if sig, core, ok := killedBySignal(err); ok {
		msg := fmt.Sprintf("%s: received signal: %s", cmd, sigMsg(sig))
		if core {
			msg += "; core dumped"
		}
		return msg
	}
	return fmt.Sprintf("%s: %v", cmd, err)
}

// killedBySignal reports whether err means a utility was killed by a signal,
// which signal, and whether it dumped core (nvi proc_wait WIFSIGNALED).
func killedBySignal(err error) (syscall.Signal, bool, bool) {
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return 0, false, false
	}
	ws, ok := exitErr.Sys().(syscall.WaitStatus)
	if !ok || !ws.Signaled() {
		return 0, false, false
	}
	return ws.Signal(), ws.CoreDump(), true
}

// utilityFailed reports whether err means a utility ran and failed: it exited
// nonzero or was killed by a signal. nvi's proc_wait returns 1 for both, and
// a filter read or write fails with it (ex_filter.c).
func utilityFailed(err error) bool {
	if _, ok := exitedNonzero(err); ok {
		return true
	}
	_, _, ok := killedBySignal(err)
	return ok
}

// sigMsg is nvi's sigmsg (ex/ex_shell.c): the description of signal sig
// from its sigs[] table (sigNames, per platform).
func sigMsg(sig syscall.Signal) string {
	if m, ok := sigNames[sig]; ok {
		return m
	}
	return fmt.Sprintf("Unknown signal: %d", int(sig))
}

// exitStatusError reports that a shell command ran but exited nonzero. The
// in-process CommandRunner path returns it in place of the *exec.ExitError the
// spawned-shell path produces; exitedNonzero recognizes both.
type exitStatusError struct{ code int }

func (e *exitStatusError) Error() string { return fmt.Sprintf("exited with status %d", e.code) }

// exitedNonzero reports whether err means a utility ran and exited nonzero
// (as opposed to failing to launch), and its exit code. It spans both the
// spawned-shell path (*exec.ExitError) and the in-process runner path
// (*exitStatusError), so the bang callers -- which still replace the buffer or
// show output on a nonzero exit, and report only a launch failure as an error
// -- treat the two paths identically.
func exitedNonzero(err error) (int, bool) {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() >= 0 {
		return exitErr.ExitCode(), true
	}
	var statusErr *exitStatusError
	if errors.As(err, &statusErr) {
		return statusErr.code, true
	}
	return 0, false
}

// exBang implements :[range]!cmd. With a range it filters those lines; without
// one it runs the command and reports completion.
func (e *Engine) exBang(c *exCmd) error {
	if e.scr.opts.Bool("secure") {
		return fmt.Errorf("The ! command is not supported when the secure edit option is set")
	}
	cmd := trimExBlanks(c.arg)
	if cmd == "" {
		return fmt.Errorf("Usage: %s", bangUsage)
	}
	cmd, err := e.prepBang(cmd)
	if err != nil {
		return err
	}
	if c.addrCount == 0 {
		// nvi ex_bang: a modified file is written back first when
		// autowrite is set. When it is not written (a readonly file,
		// D362, or a failed write) the command is not run, and ex_bang
		// returns at once: no closing "!", and no error either.
		if err := e.bangAutoWrite(); err != nil {
			e.bangReport(err)
			return nil
		}
		err = e.runBangNoRange(cmd)
	} else {
		// Autoprint is set historically, even if the command fails (nvi).
		c.autoprint = true
		err = e.filterLines(c.addr1, c.addr2, cmd)
	}
	if errors.Is(err, errInterrupted) && e.intrMessages() {
		// nvi's ex_bang ignores the utility's failure: ex's closing "!"
		// comes, and then the interrupt is reported (D458).
		e.bangEcho("!")
		return err
	}
	if err != nil {
		return err // pre-execution failure (bad address) or interrupt
	}
	// Ex terminates with a bang, even when the utility failed (nvi ex_bang).
	// The startup sources run in ex too (D389).
	if e.scr.mode == ModeExText || e.startup {
		e.bangEcho("!")
	}
	return nil
}

// bangAutoWrite is the autowrite of a :!cmd with no address. The write's
// "file: N lines, M characters" heads the command's output in ex. In vi nvi
// has left the screen for the command before the message is shown, and it is
// lost; govi leaves it out too (D567), and what the message line held before
// (the echo of the command, D205) stays.
func (e *Engine) bangAutoWrite() error {
	s := e.scr
	msg, kind := s.msg, s.msgKind
	s.msg, s.msgKind = "", MsgNone
	if err := e.autoWrite(""); err != nil {
		return err
	}
	if s.msg != "" && (s.mode == ModeExText || e.startup) && !e.exSilent {
		e.exEchoMsg(s.msg, s.msgKind)
	}
	s.msg, s.msgKind = msg, kind
	return nil
}

// filterLines pipes lines [l1,l2] through cmd and replaces them with the output.
// This is the shared body of the vi ! operator and :[range]!cmd, so the secure
// gate here covers both (nvi marks ! as E_SECURE).
// The command argument must already be bang-expanded (prepBang); the callers
// -- exBang and the vi ! operator -- share that step, as nvi's do via ex_bang.
func (e *Engine) filterLines(l1, l2 int64, cmd string) error {
	if e.scr.opts.Bool("secure") {
		return fmt.Errorf("The ! command is not supported when the secure edit option is set")
	}
	if e.noShell() {
		// nvi ex_filter fails before touching the buffer, and ex_bang
		// ignores the failure (D365).
		e.bangReport(errors.New(noShellMsg))
		return nil
	}
	s := e.scr
	if l1 < 1 || l2 > s.lineCount() || l1 > l2 {
		return fmt.Errorf("Invalid address")
	}
	outLines, err := e.runShellLines(cmd, s.fileBytes(l1, l2), e.bangCols(), e.bangRows())
	if errors.Is(err, errInterrupted) {
		// ^C: leave the buffer unchanged (D449), report "Interrupted"; ex
		// says first how the utility ended (D458).
		e.reportIntr(cmd, err)
		return err
	}
	if err != nil {
		// nvi still replaces the filtered lines with stdout/stderr even when
		// the utility exits non-zero (ex_filter.c reads the pipe before wait)
		// and reports the failure as a message, not a command error. A launch
		// failure leaves the buffer unchanged.
		if _, ok := exitedNonzero(err); !ok {
			e.filterBangError(cmd, err)
			return nil
		}
	}

	e.beginChange()
	// The replaced lines are cut into the default buffer first (nvi
	// ex/ex_filter.c: cut(sp, NULL, fm, tm, CUT_LINEMODE) before del), not
	// into "1.
	if last := min(l2, s.store.Lines()); last >= l1 {
		s.regs.StoreYank(0, e.collectLines(l1, last))
	}
	// Only real lines are deleted: the vi ! operator on an empty file filters
	// its one phantom line, which is not in the store.
	for i := min(l2, s.store.Lines()); i >= l1; i-- {
		s.deleteLine(i)
		s.rpt[rptDeleted]++ // nvi common/delete.c del
	}
	at := l1 - 1
	s.appendLines(at, outLines)
	s.rptCount(rptAdded, int64(len(outLines))) // nvi ex/ex_filter.c
	// No output leaves the file empty (0 lines), as in nvi, so a later :w
	// writes 0 bytes rather than a phantom "\n".
	e.endChange()
	tl := clampLine(s, l1)
	s.cursor = Pos{Line: tl, Col: s.nviNonblank(tl)}
	if err != nil {
		e.bangError(cmd, err) // nonzero exit, reported after the replacement
	}
	return nil
}

// writeToCommand implements :[range]w !cmd -- pipe the addressed lines (default
// the whole file) to cmd's standard input and show its output. Unlike :range!cmd
// the buffer is left unchanged (nvi ex/ex_write.c, the "!" target).
func (e *Engine) writeToCommand(c *exCmd, cmd string) error {
	if e.scr.opts.Bool("secure") {
		return errors.New(secureWriteMsg)
	}
	s := e.scr
	l1, l2 := int64(1), s.lineCount()
	if c.addrCount > 0 {
		l1, l2 = c.addr1, c.addr2
	}
	if l1 < 1 || l2 > s.lineCount() || l1 > l2 {
		return fmt.Errorf("Invalid address")
	}
	// nvi's write filter bang-expands its argument but does not update the
	// last bang command or redisplay it (ex_write.c).
	cmd, _, err := e.expandBang(cmd)
	if err != nil {
		return err
	}
	if e.noShell() {
		// ex_filter refuses (D365). nvi's write filter has already
		// asked for the wait (ex_write.c SC_EX_WAIT_YES), so in vi the
		// message comes with the continue prompt.
		if e.scr.mode != ModeExText {
			e.exWaitYes = true
		}
		return errors.New(noShellMsg)
	}
	out, err := e.runShellCmd(cmd, s.fileBytes(l1, l2).String(), e.bangCols(), e.bangRows())
	if errors.Is(err, errInterrupted) {
		// ^C: report "Interrupted". In ex mode, as nvi's filter_ldisplay
		// shows each line as it comes, what the utility wrote is shown,
		// and how it ended (D458); vi shows nothing.
		e.intrUnseen = true
		if e.intrMessages() {
			if out, werr, ok := intrResult(err); ok {
				if out != "" {
					e.presentFilterOutput(out)
				}
				if utilityFailed(werr) {
					e.bangError(cmd, werr)
				}
			}
		}
		return err
	}
	if err != nil {
		// Like a filter, still show stdout/stderr when the utility fails;
		// only a failure to launch is reported before any output.
		if !utilityFailed(err) {
			return fmt.Errorf("%s: %v", cmd, err)
		}
	}
	e.presentFilterOutput(out)
	if err != nil && e.scr.mode == ModeExText {
		// nvi's write filter fails when the utility does (ex_filter.c
		// proc_wait), so ex prints no closing "!" and a script stops
		// (ex.c sets SC_EXIT_FORCE when G_SCRIPTED) (D301).
		return errors.New(bangErrorMsg(cmd, err))
	}
	if e.scr.mode != ModeExText {
		// nvi waits after a write filter even when the utility wrote
		// nothing, "the visual cue that the program hadn't written
		// anything" (ex_write.c SC_EX_WAIT_YES), so there is no
		// "(command completed)".
		if e.scr.msg == "(command completed)" {
			e.scr.msg, e.scr.msgKind = "", MsgNone
		}
		e.exWaitYes = true
	}
	if err != nil {
		e.bangError(cmd, err)
	}
	// Ex terminates with a bang, even when the utility failed (nvi ex_write).
	if e.scr.mode == ModeExText {
		e.bangEcho("!")
	}
	return nil
}

// readFromCommand implements :[line]r !cmd -- run cmd via the shell and return
// its output as lines to insert into the buffer (nvi ex/ex_read.c). failed is
// set, with err nil, when the utility ran and failed: its output is still
// read in (ex_filter.c reads the pipe before proc_wait), but the command
// fails (see exRead): in vi with no message (errQuiet) unless a signal killed
// the utility. It is also set, to errInterrupted, when a
// utility reading the terminal was interrupted. In the terminal the utility
// reads the terminal (runReadTerminal); elsewhere its standard input is
// empty.
func (e *Engine) readFromCommand(cmd string) (lines []buffer.Image, failed, err error) {
	if e.scr.opts.Bool("secure") {
		return nil, nil, errors.New(secureReadMsg)
	}
	cmd, modified, err := e.expandBang(cmd)
	if err != nil {
		return nil, nil, err
	}
	// nvi's read filter also sets the last bang command, and displays it
	// before running: vi only when expansion changed it, ex always at least
	// the "!" (ex_read.c R_FILTER). Unlike :! and :w !, ex shows it even in
	// a -s script: ex_read.c does not test SC_EX_SILENT.
	e.lastBang = cmd
	if e.scr.mode == ModeExText {
		echo := "!"
		if modified {
			echo += cmd
		}
		e.exEcho(echo)
	} else if modified {
		// As bangEcho in vi, but in a silent session too.
		e.scr.msg, e.scr.msgKind = "!"+cmd, MsgNone
	}
	if e.noShell() {
		return nil, nil, errors.New(noShellMsg) // ex_filter (D365)
	}
	if tr, rd, ok := e.readTerminal(); ok {
		// The terminal is the utility's input (D318). A ^C there may
		// leave output read before it: nvi reads that in, and the
		// command then fails "Interrupted" (exRead).
		lines, err = e.runReadTerminal(tr, rd, cmd)
		if errors.Is(err, errInterrupted) {
			e.reportIntr(cmd, err) // ex: how it ended (D458)
			e.intrUnseen = true
			return lines, errInterrupted, nil
		}
	} else {
		lines, err = e.runShellLines(cmd, nil, e.bangCols(), e.bangRows())
	}
	if errors.Is(err, errInterrupted) {
		e.reportIntr(cmd, err) // ex: how it ended (D458)
		e.intrUnseen = true
		return nil, nil, err // ^C: insert nothing, report "Interrupted"
	}
	if err != nil {
		if !utilityFailed(err) {
			return nil, nil, fmt.Errorf("%s: %v", cmd, err)
		}
		// The command fails (ex_filter.c proc_wait). In vi a nonzero exit
		// status fails it silently, "historic practice" (proc_wait's
		// silent argument is set for FILTER_READ in SC_VI); a signal is
		// still reported (D329).
		if _, _, sig := killedBySignal(err); e.scr.mode == ModeExText || sig {
			failed = errors.New(bangErrorMsg(cmd, err))
		} else {
			failed = errQuiet
		}
	}
	return lines, failed, nil
}

// bangUsage is the usage of the ! command (nvi ex/ex_cmd.c).
const bangUsage = "[line [,line]] ! command"

// secureBangMsg is nvi's EXM_SECURE message for the ! command.
const secureBangMsg = "The ! command is not supported when the secure edit option is set"

// secureReadMsg and secureWriteMsg are nvi's EXM_SECURE_F messages for
// :r !cmd and :w !cmd (ex_util.c ex_wemsg, "284|That form of %s is not
// supported when the secure edit option is set").
const (
	secureReadMsg  = "That form of read is not supported when the secure edit option is set"
	secureWriteMsg = "That form of write is not supported when the secure edit option is set"
)

// startFilter implements the vi ! operator: prompt with "!" on the status line
// while the filter command is entered (nvi's v_filter / v_tcmd).
func (e *Engine) startFilter(l1, l2 int64) {
	// The prompt takes the message row: a "Search wrapped" from the
	// motion (!/pat) is gone with it, as in nvi (D201).
	if e.scr.msg == searchWrappedMsg {
		e.scr.msg, e.scr.msgKind = "", MsgNone
	}
	e.scr.mode = ModeExColon
	e.scr.cmdPrefix = '!'
	e.scr.colon = nil
	e.scr.filterL1, e.scr.filterL2 = l1, l2
	e.startPromptInput()
}

// filterAbandoned ends a vi ! command whose prompt was left with nothing
// typed: <CR> or <escape> on the empty prompt, or a backspace over the '!'.
// nvi's v_filter returns success for any end of the prompt other than
// TERM_OK (vi/v_ex.c: "Check to see if the user changed their mind"), so the
// command still sets dot, though nothing changed and no undo step is made. A
// later '.' runs the previous bang command over its lines, or fails with
// "No previous command to replace "!"" when there is none (v_filter's
// VC_ISDOT path expands "!" with argv_exp1).
func (e *Engine) filterAbandoned() {
	if m := e.vi; m != nil && !m.replaying {
		m.yanked = true // sets dot without changing the buffer
		m.keepColumn()  // operate has seen to it
		m.finishCommand(e)
	}
}

// fileBytes returns lines [l1,l2] as a file would hold them, for a command to
// read: nothing for the one line vi shows of an empty file (D100). A line that
// cannot be read is an empty one, and is reported (TakeReadErr).
func (s *screen) fileBytes(l1, l2 int64) *buffer.Bytes {
	t := new(buffer.Bytes)
	l2 = min(l2, s.store.Lines())
	for l1 <= l2 {
		n, _, err := buffer.WriteLines(s.store, t, l1, l2, false, nil)
		if l1 += n; err != nil {
			t.Write([]byte{'\n'})
			l1++
		}
	}
	return t
}

// splitOutputLines returns the lines of a command's output.
func splitOutputLines(s string) []buffer.Image {
	var w buffer.LineWriter
	io.WriteString(&w, s)
	lines, _ := w.Lines()
	return lines
}
