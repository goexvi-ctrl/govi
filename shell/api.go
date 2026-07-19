// Package shell implements a small ksh-like shell in which every command is
// a builtin. It can open, read, and write files, but it never executes an
// external program: there is no call to exec anywhere in the package.
//
// A shell is created with New, given a set of streams with NewIO or StdIO,
// and driven with Run, RunFile, or REPL:
//
//	sh := shell.New()
//	sh.SetOptions(shell.Options{Errexit: true})
//	status := sh.Run(`for f in *.go; do echo "$f"; done`, shell.StdIO())
//
// A Shell holds mutable state (variables, functions, options, the current
// working directory of the process) and is not safe for concurrent use.
package shell

import (
	"fmt"
	"io"
	"os"
	"sort"
)

// Options are the shell option flags, corresponding to the set builtin.
type Options struct {
	Errexit bool // -e: exit on the first command failure
	Xtrace  bool // -x: print commands as they execute
	Nounset bool // -u: error on expansion of an unset variable
	Noglob  bool // -f: disable pathname expansion
}

// SetOptions replaces the shell option flags.
func (s *Shell) SetOptions(o Options) {
	s.opts = shellOpts{errexit: o.Errexit, xtrace: o.Xtrace, nounset: o.Nounset, noglob: o.Noglob}
}

// Options reports the current shell option flags.
func (s *Shell) Options() Options {
	return Options{s.opts.errexit, s.opts.xtrace, s.opts.nounset, s.opts.noglob}
}

// NewIO returns the stream set a shell reads and writes through. Any of the
// arguments may be nil, in which case that stream is discarded (or, for in,
// reads as an immediate EOF).
func NewIO(in io.Reader, out, err io.Writer) *IO {
	if in == nil {
		in = eofReader{}
	}
	if out == nil {
		out = io.Discard
	}
	if err == nil {
		err = io.Discard
	}
	return &IO{in: in, out: out, err: err}
}

// StdIO returns the streams of the current process.
func StdIO() *IO { return NewIO(os.Stdin, os.Stdout, os.Stderr) }

// In, Out, and Err return the streams of an IO. A builtin registered with
// RegisterBuiltin uses them to read its input and write its results, rather
// than touching the process streams directly, so that it works under
// redirection and in pipelines.
func (p *IO) In() io.Reader { return p.in }

// Out returns the standard output stream.
func (p *IO) Out() io.Writer { return p.out }

// Err returns the standard error stream.
func (p *IO) Err() io.Writer { return p.err }

// SetArgs sets $0 and the positional parameters.
func (s *Shell) SetArgs(name0 string, params ...string) {
	s.name0 = name0
	s.params = append([]string(nil), params...)
}

// Args returns $0 followed by the positional parameters.
func (s *Shell) Args() []string {
	return append([]string{s.name0}, s.params...)
}

// Status returns the exit status of the last command run.
func (s *Shell) Status() int { return s.status }

// Exited reports whether the shell was terminated by the exit builtin.
func (s *Shell) Exited() bool { return s.exited }

// SetInteractive marks the shell as interactive. Interactive shells report
// expansion errors without aborting the current input.
func (s *Shell) SetInteractive(v bool) { s.interactive = v }

// Var returns the value of a shell variable.
func (s *Shell) Var(name string) (string, bool) { return s.getVar(name) }

// SetVar sets a shell variable.
func (s *Shell) SetVar(name, val string) { s.setVar(name, val) }

// Unset removes a shell variable.
func (s *Shell) Unset(name string) { s.unsetVar(name) }

// Export sets a variable and marks it for export, as the export builtin does.
func (s *Shell) Export(name, val string) {
	s.setVar(name, val)
	s.exported[name] = true
}

// Func reports whether a shell function of the given name is defined.
func (s *Shell) Func(name string) bool { _, ok := s.funcs[name]; return ok }

// RunFile reads path and runs it, with $0 set to path and the positional
// parameters set to args. It returns the exit status; a status of 127 with a
// non-nil error means the file could not be read.
func (s *Shell) RunFile(path string, args []string, sio *IO) (int, error) {
	data, err := readFileString(path)
	if err != nil {
		s.status = 127
		return s.status, err
	}
	s.SetArgs(path, args...)
	return s.Run(data, sio), nil
}

// RunExitTrap runs the EXIT trap, if one is set. Call it once, after the
// shell's final input has been run.
func (s *Shell) RunExitTrap(sio *IO) { s.runExitTrap(sio) }

// REPL reads commands from sio.in and runs them until end of input or an exit
// builtin, prompting on sio.err with $PS1 and $PS2. Input that is not yet a
// complete command (an unterminated quote, an open if, and so on) is carried
// over to the next line.
func (s *Shell) REPL(sio *IO) {
	s.interactive = true
	acc := ""
	for {
		prompt := s.prompt("PS1", "ish$ ")
		if acc != "" {
			prompt = s.prompt("PS2", "> ")
		}
		fmt.Fprint(sio.err, prompt)
		line, err := readLine(sio.in)
		if err != nil && line == "" && acc == "" {
			fmt.Fprintln(sio.err)
			return
		}
		acc += line + "\n"
		if _, perr := parseScript(acc); perr == ErrIncomplete && err == nil {
			continue
		}
		src := acc
		acc = ""
		func() {
			defer func() {
				if r := recover(); r != nil {
					fmt.Fprintf(sio.err, "%s: panic: %v\n", s.name0, r)
					s.status = 2
				}
			}()
			s.Run(src, sio)
		}()
		if err != nil || s.exited {
			return
		}
	}
}

func (s *Shell) prompt(name, def string) string {
	if v, ok := s.getVar(name); ok {
		return v
	}
	return def
}

// A LineREPL drives the shell one input line at a time. It is the interactive
// loop of REPL turned inside out, for a host that supplies input from a UI
// (a text field, say) rather than an io.Reader and wants to render the prompt
// and output itself: think a shell pane in a GUI editor. Like REPL it carries
// an incomplete command (an unterminated quote, an open if/for) over to the
// next line and shows PS2 until it completes.
type LineREPL struct {
	sh  *Shell
	acc string // accumulated continuation lines, "" between commands
}

// LineREPL returns a line-at-a-time interactive driver for the shell, marking
// it interactive (expansion errors are reported without aborting).
func (s *Shell) LineREPL() *LineREPL {
	s.interactive = true
	return &LineREPL{sh: s}
}

// Continued reports whether the driver is mid-command, awaiting continuation
// lines. Hosts show the PS2 prompt while it is true, PS1 otherwise.
func (r *LineREPL) Continued() bool { return r.acc != "" }

// Prompt is the prompt to show for the next input line: $PS2 (default "> ")
// mid-command, else $PS1 (default "ish$ ").
func (r *LineREPL) Prompt() string {
	if r.acc != "" {
		return r.sh.prompt("PS2", "> ")
	}
	return r.sh.prompt("PS1", "ish$ ")
}

// Feed supplies one input line (without its trailing newline) and runs it once
// it completes a command, writing output and errors to sio. When the line only
// continues an unfinished command it is buffered and Feed returns with ran
// false. Feed reports whether the shell has exited (an exit builtin ran), after
// which the host should stop feeding and close the session.
func (r *LineREPL) Feed(line string, sio *IO) (ran, exited bool) {
	r.acc += line + "\n"
	if _, perr := parseScript(r.acc); perr == ErrIncomplete {
		return false, false
	}
	src := r.acc
	r.acc = ""
	func() {
		defer func() {
			if rec := recover(); rec != nil {
				fmt.Fprintf(sio.err, "%s: panic: %v\n", r.sh.name0, rec)
				r.sh.status = 2
			}
		}()
		r.sh.Run(src, sio)
	}()
	return true, r.sh.exited
}

// BuiltinFunc is the implementation of a builtin command. It returns the
// exit status of the command.
type BuiltinFunc func(s *Shell, sio *IO, args []string) int

// RegisterBuiltin adds a builtin command, replacing any existing one of the
// same name. args excludes the command name itself. The table of builtins is
// global to the package, so register before starting any shell.
func RegisterBuiltin(name, desc string, fn BuiltinFunc) {
	reg(name, desc, builtinFn(fn))
}

// Builtins returns the names of all builtin commands, sorted.
func Builtins() []string {
	names := make([]string, 0, len(builtinTab))
	for name := range builtinTab {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
