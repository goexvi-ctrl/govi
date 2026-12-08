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
			e.startupOut = append(e.startupOut, fmt.Sprintf("%s, %d: %v", name, i+1, err))
			if strings.TrimSpace(strings.Join(lines[i+1:], "")) != "" {
				e.startupOut = append(e.startupOut,
					fmt.Sprintf("%s, %d: Ex command failed: pending commands discarded", name, i+1))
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

func (e *SourceError) Error() string { return fmt.Sprintf("%s, %d: %v", e.File, e.Line, e.Err) }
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
		var pe *fs.PathError
		if errors.As(err, &pe) {
			return fmt.Errorf("%s: %s", name, sysErrText(pe.Err))
		}
		return err
	}
	if len(data) > maxExrcSize {
		return fmt.Errorf("%s: %s", name, sysErrText(syscall.ENOMEM))
	}

	e.sourcing++
	oldName, oldLine := e.ifName, e.ifLine
	defer func() { e.sourcing--; e.ifName, e.ifLine = oldName, oldLine }()
	for i, raw := range strings.Split(string(data), "\n") {
		line := rcLine(raw)
		if line == "" || strings.HasPrefix(line, "\"") {
			continue
		}
		e.ifName, e.ifLine = name, i+1
		if err := e.exExecute(line); err != nil {
			var se *SourceError
			if errors.As(err, &se) || errors.Is(err, errInterrupted) || err == errSilent {
				return err // already located in a nested file, ^C, or no message
			}
			return &SourceError{File: name, Line: i + 1, Err: err}
		}
		if e.Interrupted() {
			return errInterrupted // ex.c:1384 an interrupt acts as an error
		}
		if e.quit {
			return nil
		}
	}
	return nil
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
