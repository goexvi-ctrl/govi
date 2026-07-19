package shell

import (
	"fmt"
	"io"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"sync"
)

// IO carries the standard streams for a command.
type IO struct {
	in  io.Reader
	out io.Writer
	err io.Writer
}

type shellOpts struct {
	errexit bool // -e
	xtrace  bool // -x
	nounset bool // -u
	noglob  bool // -f
}

type savedVar struct {
	val      string
	exists   bool
	exported bool
}

type frame map[string]savedVar // saved outer values of function locals

type Shell struct {
	vars        map[string]string
	exported    map[string]bool
	funcs       map[string]*FuncDef
	params      []string
	name0       string
	status      int
	opts        shellOpts
	frames      []frame
	traps       map[string]string
	loopDepth   int
	condDepth   int // >0: inside a condition context (errexit suppressed)
	interactive bool
	substStatus int // exit status of the last command substitution
	curBase     *IO // IO of the currently executing simple command, pre-redirection
	execSwap    bool
	bgWG        *sync.WaitGroup
	optIndex    int // getopts state
	optSub      int
	exited      bool // an exit builtin terminated the shell
}

func New() *Shell {
	s := &Shell{
		vars:     map[string]string{},
		exported: map[string]bool{},
		funcs:    map[string]*FuncDef{},
		traps:    map[string]string{},
		name0:    "ish",
		bgWG:     &sync.WaitGroup{},
	}
	for _, kv := range os.Environ() {
		if eq := strings.IndexByte(kv, '='); eq > 0 {
			name := kv[:eq]
			if validName(name) {
				s.vars[name] = kv[eq+1:]
				s.exported[name] = true
			}
		}
	}
	if wd, err := os.Getwd(); err == nil {
		s.vars["PWD"] = wd
	}
	return s
}

func (s *Shell) clone() *Shell {
	n := &Shell{
		vars:        make(map[string]string, len(s.vars)),
		exported:    make(map[string]bool, len(s.exported)),
		funcs:       make(map[string]*FuncDef, len(s.funcs)),
		params:      append([]string(nil), s.params...),
		name0:       s.name0,
		status:      s.status,
		opts:        s.opts,
		traps:       map[string]string{},
		interactive: s.interactive,
		bgWG:        s.bgWG,
	}
	for k, v := range s.vars {
		n.vars[k] = v
	}
	for k, v := range s.exported {
		n.exported[k] = v
	}
	for k, v := range s.funcs {
		n.funcs[k] = v
	}
	return n
}

func (s *Shell) getVar(name string) (string, bool) {
	if v, ok := s.vars[name]; ok {
		return v, true
	}
	if name == "RANDOM" {
		return strconv.Itoa(rand.Intn(32768)), true
	}
	return "", false
}

func (s *Shell) setVar(name, val string) {
	s.vars[name] = val
}

func (s *Shell) unsetVar(name string) {
	delete(s.vars, name)
	delete(s.exported, name)
}

// ifs returns the field-splitting characters.
func (s *Shell) ifs() string {
	if v, ok := s.vars["IFS"]; ok {
		return v
	}
	return " \t\n"
}

// positional returns $n (1-based).
func (s *Shell) positional(n int) string {
	if n == 0 {
		return s.name0
	}
	if n <= len(s.params) {
		return s.params[n-1]
	}
	return ""
}

// specialVar handles $? $$ $# $! $- and digits; ok=false if not special.
func (s *Shell) specialVar(name string) (string, bool) {
	switch name {
	case "?":
		return strconv.Itoa(s.status), true
	case "$":
		return strconv.Itoa(os.Getpid()), true
	case "#":
		return strconv.Itoa(len(s.params)), true
	case "!":
		return "0", true
	case "-":
		f := ""
		if s.opts.errexit {
			f += "e"
		}
		if s.opts.xtrace {
			f += "x"
		}
		if s.opts.nounset {
			f += "u"
		}
		if s.opts.noglob {
			f += "f"
		}
		return f, true
	case "0":
		return s.name0, true
	}
	if n, err := strconv.Atoi(name); err == nil && n >= 0 {
		return s.positional(n), true
	}
	return "", false
}

// Run parses and executes src. Syntax errors are reported on io.err.
func (s *Shell) Run(src string, sio *IO) int {
	prog, err := parseScript(src)
	if err != nil {
		if err == ErrIncomplete {
			fmt.Fprintf(sio.err, "%s: syntax error: unexpected end of file\n", s.name0)
		} else {
			fmt.Fprintf(sio.err, "%s: %v\n", s.name0, err)
		}
		s.status = 2
		return s.status
	}
	if err := s.runList(prog, sio); err != nil {
		if ee, ok := err.(exitErr); ok {
			s.status = ee.code
			s.exited = true
		} else {
			fmt.Fprintf(sio.err, "%s: %v\n", s.name0, err)
		}
	}
	return s.status
}

// runExitTrap executes the EXIT trap, if any.
func (s *Shell) runExitTrap(sio *IO) {
	cmd, ok := s.traps["EXIT"]
	if !ok || cmd == "" {
		return
	}
	delete(s.traps, "EXIT")
	if prog, err := parseScript(cmd); err == nil {
		saved := s.status
		_ = s.runList(prog, sio)
		s.status = saved
	}
}

// readLine reads one line (without the newline) byte-at-a-time so that
// consecutive reads from the same stream do not over-consume.
func readLine(r io.Reader) (string, error) {
	var b []byte
	buf := make([]byte, 1)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			if buf[0] == '\n' {
				return string(b), nil
			}
			b = append(b, buf[0])
		}
		if err != nil {
			if len(b) > 0 && err == io.EOF {
				return string(b), nil
			}
			return string(b), err
		}
	}
}
