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

func (e *Engine) runStartupScript(name, text string) error {
	e.startup = true
	defer func() { e.startup = false }()

	lines := strings.Split(text, "\n")
	for i, raw := range lines {
		line := strings.TrimRight(raw, "\r")
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "\"") {
			continue
		}
		if err := e.exExecute(line); err != nil {
			fmt.Fprintf(os.Stderr, "govi: %s:%d: %v\n", name, i+1, err)
		}
		if e.quit {
			return nil
		}
	}
	return nil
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
	defer func() { e.sourcing-- }()
	for i, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(strings.TrimRight(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "\"") {
			continue
		}
		if err := e.exExecute(line); err != nil {
			var se *SourceError
			if errors.As(err, &se) || errors.Is(err, errInterrupted) {
				return err // already located in a nested file, or ^C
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
