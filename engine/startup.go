package engine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"syscall"
)

const maxExrcSize = 1 << 20 // 1 MiB, matching nvi ex_source.c

// runStartupScript runs the commands of one startup source -- EXINIT, NEXINIT
// or an exrc file -- before any file has been read in. As in nvi (ex/ex_init.c
// ex_run_str / ex_run_file, then ex_cmd), the first command that fails ends the
// source: its later lines do not run. The error is reported as
// "name, line: message" (msgq's if_name prefix), followed, when more commands
// were left, by "Ex command failed: pending commands discarded" (ex/ex.c
// ex_cmd). The messages are kept for the host to show before the first screen
// with "Press Enter to continue" (see TakeStartupOutput). A carriage return is
// part of the line, as in nvi, so a CRLF file fails on its first command.
func (e *Engine) runStartupScript(name, text string) error {
	e.startup = true
	e.noFileYet = true
	defer func() { e.startup = false; e.noFileYet = false }()

	lines := strings.Split(text, "\n")
	for i, raw := range lines {
		line := rcLine(raw)
		if line == "" || strings.HasPrefix(line, "\"") {
			continue
		}
		if err := e.exExecute(line); err != nil && err != errSilent {
			if strings.TrimSpace(strings.Join(lines[i+1:], "")) != "" {
				err = withDiscard(err)
			}
			for _, m := range strings.Split(err.Error(), "\n") {
				if m == "" {
					continue // errQuiet: the command failed with no message
				}
				e.startupError(fmt.Sprintf("%s, %d: %s", name, i+1, m))
			}
			return nil
		}
		if e.quit {
			return nil
		}
	}
	return nil
}

// needFileYet is nvi's check for a command run before any file has been read
// in (the startup sources; sp->ep == NULL): a command that works on the file's
// text fails with "The X command requires that a file have already been read
// in" (ex/ex.h NEEDFILE), and so does any address, with "Command failed, no
// file read in yet." for a bare address (ex/ex.c ex_badaddr).
func (e *Engine) needFileYet(c *exCmd) error {
	if !e.noFileYet {
		return nil
	}
	if c.def == nil {
		if c.addrCount > 0 {
			return errors.New("Command failed, no file read in yet.")
		}
		return nil
	}
	name := c.def.full
	switch name {
	case "substitute":
		name = "s"
	case "vglobal":
		name = "v"
	}
	if c.addrCount > 0 || needFileCmds[c.def.full] {
		return fmt.Errorf("The %s command requires that a file have already been read in", name)
	}
	return nil
}

// needFileCmds are the commands whose nvi handlers start with NEEDFILE.
var needFileCmds = map[string]bool{
	"append": true, "insert": true, "change": true, "global": true, "vglobal": true,
	"put": true, "k": true, "mark": true, "delete": true, "=": true, "yank": true,
	"file": true, "join": true, "move": true, "copy": true, "t": true,
	"preserve": true, "print": true, "list": true, "number": true, "#": true,
	"<": true, ">": true, "substitute": true, "&": true, "~": true,
	"write": true, "wq": true, "wn": true, "xit": true,
}

// rcLine trims the blanks around a line of a startup or :source file, but
// not a blank that a ^V quotes (nvi ex.c QUOTING NOTE; D160). A
// <carriage-return> is not a blank: it stays, so a CR-LF file fails as in
// nvi (D183, D137), and "map x :s/a/b/^V^M" keeps its <carriage-return>.
func rcLine(raw string) string {
	s := strings.TrimLeft(raw, " \t")
	end := len(strings.TrimRight(s, " \t"))
	q := 0
	for q < end && s[end-1-q] == 0x16 {
		q++
	}
	if q%2 == 1 && end < len(s) {
		end++
	}
	return s[:end]
}

// maxSourceDepth bounds :source nesting. nvi has no limit -- a file that
// sources itself with no error to stop it loops until interrupted -- but govi
// runs nested files recursively, so an unbounded chain would overflow the Go
// stack and kill the editor (losing the buffer) instead.
const maxSourceDepth = 1000

// SourceError is a command failure inside a :source'd file. Its text carries the
// file name and line, as nvi's msgq prefixes messages with if_name/if_lno while
// a file is being sourced ("s.ex, 2: The bogus command is unknown").
type SourceError struct {
	File string
	Line int
	Err  error
}

func (e *SourceError) Error() string {
	// Each message of the error gets the place (a failure that discarded
	// the rest of the file is two messages).
	var msgs []string
	for _, m := range strings.Split(e.Err.Error(), "\n") {
		if m != "" { // errQuiet: a failure with no message
			msgs = append(msgs, fmt.Sprintf("%s, %d: %s", e.File, e.Line, m))
		}
	}
	return strings.Join(msgs, "\n")
}
func (e *SourceError) Unwrap() error { return e.Err }

// exSource implements :so[urce] file (nvi ex_source.c; ex_cmd.c:331 syntax
// "f1r"): no address, exactly one file name after %/#/~ expansion. The file's
// commands run as if typed, and the first failing command ends the file and
// everything still pending: nvi queues the file with ex_run_str
// (ex_init.c:271) and, on an error, ex_cmd discards every pending command
// (ex.c:1596 "Ex command failed: pending commands discarded"), so the later
// lines of the file -- and of any file that sourced it -- never run.
func (e *Engine) exSource(c *exCmd) error {
	const usage = "Usage: so[urce] file"
	if c.addrCount > 0 {
		return errors.New(usage) // ex.c:927 an address on a no-address command
	}
	arg := strings.TrimSpace(c.arg)
	if arg == "" {
		return errors.New(usage)
	}
	names, err := e.expandFileArgs(arg)
	if err != nil {
		return err
	}
	if len(names) != 1 {
		return errors.New(usage)
	}
	name := names[0]
	if e.sourcing >= maxSourceDepth {
		return fmt.Errorf("%s: too many nested source commands", name)
	}
	data, err := os.ReadFile(e.resolvePath(name))
	if err != nil {
		return fileSysErr(name, err) // ex_source.c: msgq_str M_SYSERR
	}
	if len(data) > maxExrcSize {
		return fmt.Errorf("Error: %s: %s", name, sysErrText(syscall.ENOMEM))
	}

	e.sourcing++
	return e.sourceRun(name, strings.Split(string(data), "\n"), 0, e.ifName, e.ifLine)
}

// sourceRun runs the lines of a sourced file from the i'th on. A line that
// waits for :s///c answers stops the run, which goes on when the session is
// over: nvi reads the answers inside the command. oldName and oldLine are
// the place to go back to when the file is done.
func (e *Engine) sourceRun(name string, lines []string, i int, oldName string, oldLine int) error {
	done := func(err error) error {
		e.sourcing--
		e.ifName, e.ifLine = oldName, oldLine
		return err
	}
	fail := func(lno int, err error) error {
		var se *SourceError
		var q confirmQuitErr
		switch {
		case errors.As(err, &q):
			return withDiscard(err) // q at a question: as an interrupt
		case errors.As(err, &se) || errors.Is(err, errInterrupted) || err == errSilent:
			return err // already located in a nested file, ^C, or no message
		}
		// The rest of the file, and whatever sourced it, is discarded.
		return &SourceError{File: name, Line: lno, Err: withDiscard(err)}
	}
	for ; i < len(lines); i++ {
		line := rcLine(lines[i])
		if line == "" || strings.HasPrefix(line, "\"") {
			continue
		}
		e.ifName, e.ifLine = name, i+1
		err := e.exExecute(line)
		if sc := e.scr.subConfirm; sc != nil {
			lno := i + 1
			sc.then = append(sc.then, func(err error) error {
				if err != nil {
					return done(fail(lno, err))
				}
				return e.sourceRun(name, lines, lno, oldName, oldLine)
			})
			return nil
		}
		if err != nil {
			return done(fail(i+1, err))
		}
		if e.Interrupted() {
			return done(errInterrupted) // ex.c:1384 an interrupt acts as an error
		}
		if e.quit {
			return done(nil)
		}
	}
	return done(nil)
}

// fileSysErr is nvi's M_SYSERR report about a file (common/msg.c msgq_str
// with M_SYSERR): "Error: name: reason", naming the file as the user gave it.
// An operating-system error carries the path the system call used (an
// absolute path, or the temp file of an atomic write); only its errno text is
// kept. Any other error (an interrupt, a message already in nvi's words) is
// returned as it is.
func fileSysErr(name string, err error) error {
	var pe *fs.PathError
	var le *os.LinkError
	var se *os.SyscallError
	switch {
	case errors.As(err, &pe):
		err = pe.Err
	case errors.As(err, &le):
		err = le.Err
	case errors.As(err, &se):
		err = se.Err
	default:
		return err
	}
	return fmt.Errorf("Error: %s: %s", name, sysErrText(err))
}

// sysErrText renders a system error the way strerror(3) does for nvi's
// M_SYSERR messages: Go's errno text with its first letter capitalized.
func sysErrText(err error) string {
	s := err.Error()
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
