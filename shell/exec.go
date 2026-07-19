package shell

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
)

// Control-flow sentinels.
type exitErr struct{ code int }
type returnErr struct{ code int }
type breakErr struct{ n int }
type continueErr struct{ n int }

func (e exitErr) Error() string     { return fmt.Sprintf("exit %d", e.code) }
func (e returnErr) Error() string   { return fmt.Sprintf("return %d", e.code) }
func (e breakErr) Error() string    { return "break" }
func (e continueErr) Error() string { return "continue" }

type eofReader struct{}

func (eofReader) Read([]byte) (int, error) { return 0, io.EOF }

func (s *Shell) runList(l *List, sio *IO) error {
	for _, ao := range l.AndOrs {
		if ao.Bg {
			cl := s.clone()
			s.bgWG.Add(1)
			go func(ao *AndOr) {
				defer s.bgWG.Done()
				_ = cl.runAndOr(ao, &IO{in: eofReader{}, out: sio.out, err: sio.err})
			}(ao)
			s.status = 0
			continue
		}
		if err := s.runAndOr(ao, sio); err != nil {
			return err
		}
	}
	return nil
}

func (s *Shell) runAndOr(ao *AndOr, sio *IO) error {
	negated := false
	run := func(i int, cond bool) error {
		pl := ao.Pipes[i]
		negated = pl.Negate
		if cond {
			s.condDepth++
			defer func() { s.condDepth-- }()
		}
		return s.runPipeline(pl, sio)
	}
	if err := run(0, len(ao.Ops) > 0); err != nil {
		return err
	}
	for i, op := range ao.Ops {
		if (op == "&&") != (s.status == 0) {
			continue
		}
		if err := run(i+1, i < len(ao.Ops)-1); err != nil {
			return err
		}
	}
	if s.opts.errexit && s.status != 0 && s.condDepth == 0 && !negated {
		return exitErr{s.status}
	}
	return nil
}

func (s *Shell) runPipeline(pl *Pipeline, sio *IO) error {
	var err error
	if len(pl.Cmds) == 1 {
		err = s.runCommand(pl.Cmds[0], sio)
	} else {
		var wg sync.WaitGroup
		var prev io.Reader = sio.in
		var lastErr error
		for i, cmd := range pl.Cmds {
			isLast := i == len(pl.Cmds)-1
			var pr *io.PipeReader
			var pw *io.PipeWriter
			var stdout io.Writer = sio.out
			if !isLast {
				pr, pw = io.Pipe()
				stdout = pw
			}
			sh := s
			if !isLast {
				sh = s.clone()
			}
			cio := &IO{in: prev, out: stdout, err: sio.err}
			myIn := prev
			wg.Add(1)
			go func(sh *Shell, cmd Command, cio *IO, pw *io.PipeWriter, myIn io.Reader, isLast bool) {
				defer wg.Done()
				e := sh.runCommand(cmd, cio)
				if pw != nil {
					pw.Close()
				}
				if prc, ok := myIn.(*io.PipeReader); ok {
					prc.Close()
				}
				if isLast {
					lastErr = e
				}
			}(sh, cmd, cio, pw, myIn, isLast)
			prev = pr
		}
		wg.Wait()
		err = lastErr
	}
	if pl.Negate {
		if s.status == 0 {
			s.status = 1
		} else {
			s.status = 0
		}
	}
	return err
}

func (s *Shell) runCommand(cmd Command, sio *IO) error {
	switch c := cmd.(type) {
	case *SimpleCmd:
		return s.runSimple(c, sio)
	case *IfCmd:
		return s.withRedirs(c.Redirs, sio, func(nio *IO) error {
			for _, cl := range c.Clauses {
				s.condDepth++
				err := s.runList(cl.Cond, nio)
				s.condDepth--
				if err != nil {
					return err
				}
				if s.status == 0 {
					return s.runList(cl.Body, nio)
				}
			}
			if c.Else != nil {
				return s.runList(c.Else, nio)
			}
			s.status = 0
			return nil
		})
	case *WhileCmd:
		return s.withRedirs(c.Redirs, sio, func(nio *IO) error {
			last := 0
			s.loopDepth++
			defer func() { s.loopDepth-- }()
			for {
				s.condDepth++
				err := s.runList(c.Cond, nio)
				s.condDepth--
				if err != nil {
					return err
				}
				if (s.status == 0) == c.Until {
					break
				}
				err = s.runList(c.Body, nio)
				last = s.status
				if err != nil {
					if be, ok := err.(breakErr); ok {
						if be.n > 1 {
							return breakErr{be.n - 1}
						}
						break
					}
					if ce, ok := err.(continueErr); ok {
						if ce.n > 1 {
							return continueErr{ce.n - 1}
						}
						continue
					}
					return err
				}
			}
			s.status = last
			return nil
		})
	case *ForCmd:
		return s.withRedirs(c.Redirs, sio, func(nio *IO) error {
			var items []string
			if c.HasIn {
				for _, w := range c.Words {
					fs, err := s.expandFields(w, nio)
					if err != nil {
						return s.expandFail(err, nio)
					}
					items = append(items, fs...)
				}
			} else {
				items = append(items, s.params...)
			}
			last := 0
			s.loopDepth++
			defer func() { s.loopDepth-- }()
			for _, it := range items {
				s.setVar(c.Name, it)
				err := s.runList(c.Body, nio)
				last = s.status
				if err != nil {
					if be, ok := err.(breakErr); ok {
						if be.n > 1 {
							return breakErr{be.n - 1}
						}
						break
					}
					if ce, ok := err.(continueErr); ok {
						if ce.n > 1 {
							return continueErr{ce.n - 1}
						}
						continue
					}
					return err
				}
			}
			s.status = last
			return nil
		})
	case *CaseCmd:
		return s.withRedirs(c.Redirs, sio, func(nio *IO) error {
			val, err := s.expandOne(c.Word, nio)
			if err != nil {
				return s.expandFail(err, nio)
			}
			for _, item := range c.Items {
				for _, pw := range item.Pats {
					_, pat, err := s.expandBoth(pw.Raw, nio)
					if err != nil {
						return s.expandFail(err, nio)
					}
					if matchPat(pat, val) {
						return s.runList(item.Body, nio)
					}
				}
			}
			s.status = 0
			return nil
		})
	case *GroupCmd:
		return s.withRedirs(c.Redirs, sio, func(nio *IO) error {
			if !c.Sub {
				return s.runList(c.Body, nio)
			}
			cl := s.clone()
			savedWD, _ := os.Getwd()
			err := cl.runList(c.Body, nio)
			if wd, _ := os.Getwd(); wd != savedWD && savedWD != "" {
				_ = os.Chdir(savedWD)
			}
			s.status = cl.status
			if err != nil {
				if ee, ok := err.(exitErr); ok {
					s.status = ee.code
					return nil
				}
				switch err.(type) {
				case breakErr, continueErr, returnErr:
					return nil
				}
				return err
			}
			return nil
		})
	case *FuncDef:
		s.funcs[c.Name] = c
		s.status = 0
		return nil
	}
	return fmt.Errorf("internal: unknown command type %T", cmd)
}

func (s *Shell) withRedirs(rs []*Redir, sio *IO, fn func(*IO) error) error {
	nio, cleanup, err := s.applyRedirs(rs, sio)
	if err != nil {
		fmt.Fprintf(sio.err, "%s: %v\n", s.name0, err)
		s.status = 1
		return nil
	}
	defer cleanup()
	return fn(nio)
}

// expandFail reports an expansion error; non-interactive shells exit.
func (s *Shell) expandFail(err error, sio *IO) error {
	fmt.Fprintf(sio.err, "%s: %v\n", s.name0, err)
	s.status = 1
	if !s.interactive {
		return exitErr{1}
	}
	return nil
}

// assignWords are commands whose arguments are treated as assignments
// (no field splitting of NAME=value words).
var assignWords = map[string]bool{
	"export": true, "local": true, "typeset": true, "readonly": true,
}

func (s *Shell) runSimple(c *SimpleCmd, sio *IO) error {
	s.substStatus = 0

	// expand command words
	var argv []string
	for wi, w := range c.Words {
		if wi > 0 && len(argv) > 0 && assignWords[argv[0]] {
			if name, val, ok := splitAssign(w.Raw); ok {
				v, err := s.expandOne(&Word{val}, sio)
				if err != nil {
					return s.expandFail(err, sio)
				}
				argv = append(argv, name+"="+v)
				continue
			}
		}
		fs, err := s.expandFields(w, sio)
		if err != nil {
			return s.expandFail(err, sio)
		}
		argv = append(argv, fs...)
	}

	// expand assignments
	type assignVal struct{ name, val string }
	var assigns []assignVal
	for _, a := range c.Assigns {
		v, err := s.expandOne(a.Value, sio)
		if err != nil {
			return s.expandFail(err, sio)
		}
		assigns = append(assigns, assignVal{a.Name, v})
	}

	if s.opts.xtrace {
		var parts []string
		for _, a := range assigns {
			parts = append(parts, a.name+"="+a.val)
		}
		parts = append(parts, argv...)
		fmt.Fprintf(sio.err, "+ %s\n", strings.Join(parts, " "))
	}

	if len(argv) == 0 {
		// assignments only (plus possible redirection side effects)
		nio, cleanup, err := s.applyRedirs(c.Redirs, sio)
		if err != nil {
			fmt.Fprintf(sio.err, "%s: %v\n", s.name0, err)
			s.status = 1
			return nil
		}
		_ = nio
		cleanup()
		for _, a := range assigns {
			s.setVar(a.name, a.val)
		}
		s.status = s.substStatus
		return nil
	}

	nio, cleanup, err := s.applyRedirs(c.Redirs, sio)
	if err != nil {
		fmt.Fprintf(sio.err, "%s: %v\n", s.name0, err)
		s.status = 1
		return nil
	}

	// temporary assignments for the duration of the command
	var saved []struct {
		name string
		sv   savedVar
	}
	for _, a := range assigns {
		old, ok := s.vars[a.name]
		saved = append(saved, struct {
			name string
			sv   savedVar
		}{a.name, savedVar{old, ok, s.exported[a.name]}})
		s.setVar(a.name, a.val)
	}
	restore := func() {
		for i := len(saved) - 1; i >= 0; i-- {
			if saved[i].sv.exists {
				s.vars[saved[i].name] = saved[i].sv.val
			} else {
				delete(s.vars, saved[i].name)
			}
		}
	}

	name := argv[0]
	args := argv[1:]
	prevBase := s.curBase
	s.curBase = sio
	s.execSwap = false

	var cmdErr error
	func() {
		defer func() {
			if r := recover(); r != nil {
				switch v := r.(type) {
				case exitErr:
					cmdErr = v
				case returnErr:
					cmdErr = v
				case breakErr:
					cmdErr = v
				case continueErr:
					cmdErr = v
				default:
					panic(r)
				}
			}
		}()
		switch {
		case s.funcs[name] != nil:
			cmdErr = s.callFunc(s.funcs[name], args, nio)
		case builtinTab[name] != nil:
			s.status = builtinTab[name].fn(s, nio, args)
		default:
			fmt.Fprintf(nio.err, "%s: %s: command not found (external commands are disabled)\n", s.name0, name)
			s.status = 127
		}
	}()

	s.curBase = prevBase
	restore()
	if s.execSwap {
		s.execSwap = false // exec: leave redirected files open
	} else {
		cleanup()
	}
	return cmdErr
}

func (s *Shell) callFunc(fn *FuncDef, args []string, sio *IO) error {
	oldParams := s.params
	s.params = args
	s.frames = append(s.frames, frame{})
	err := s.runCommand(fn.Body, sio)
	fr := s.frames[len(s.frames)-1]
	s.frames = s.frames[:len(s.frames)-1]
	for name, sv := range fr {
		if sv.exists {
			s.vars[name] = sv.val
			s.exported[name] = sv.exported
		} else {
			s.unsetVar(name)
		}
	}
	s.params = oldParams
	if re, ok := err.(returnErr); ok {
		s.status = re.code
		return nil
	}
	return err
}

func (s *Shell) applyRedirs(rs []*Redir, sio *IO) (*IO, func(), error) {
	if len(rs) == 0 {
		return sio, func() {}, nil
	}
	nio := &IO{sio.in, sio.out, sio.err}
	var files []*os.File
	cleanup := func() {
		for _, f := range files {
			f.Close()
		}
	}
	for _, r := range rs {
		fd := r.FD
		if r.Op == "<<" || r.Op == "<<-" {
			body := r.Here.body
			if !r.Here.quoted {
				var err error
				body, err = s.expandHere(body, sio)
				if err != nil {
					cleanup()
					return nil, nil, err
				}
			}
			nio.in = strings.NewReader(body)
			continue
		}
		target, err := s.expandOne(r.Target, sio)
		if err != nil {
			cleanup()
			return nil, nil, err
		}
		fail := func(err error) (*IO, func(), error) {
			cleanup()
			return nil, nil, err
		}
		switch r.Op {
		case "<":
			if fd > 0 {
				return fail(fmt.Errorf("input redirection for fd %d not supported", fd))
			}
			f, err := os.Open(target)
			if err != nil {
				return fail(err)
			}
			files = append(files, f)
			nio.in = f
		case ">", ">|", ">>":
			flags := os.O_WRONLY | os.O_CREATE
			if r.Op == ">>" {
				flags |= os.O_APPEND
			} else {
				flags |= os.O_TRUNC
			}
			f, err := os.OpenFile(target, flags, 0666)
			if err != nil {
				return fail(err)
			}
			files = append(files, f)
			if fd == -1 {
				fd = 1
			}
			if err := setWriter(nio, fd, f); err != nil {
				return fail(err)
			}
		case "<>":
			if fd > 0 {
				return fail(fmt.Errorf("fd %d not supported", fd))
			}
			f, err := os.OpenFile(target, os.O_RDWR|os.O_CREATE, 0666)
			if err != nil {
				return fail(err)
			}
			files = append(files, f)
			nio.in = f
		case ">&":
			if fd == -1 {
				fd = 1
			}
			if target == "-" {
				if err := setWriter(nio, fd, io.Discard); err != nil {
					return fail(err)
				}
			} else if n, aerr := strconv.Atoi(target); aerr == nil {
				w, err := getWriter(nio, n)
				if err != nil {
					return fail(err)
				}
				if err := setWriter(nio, fd, w); err != nil {
					return fail(err)
				}
			} else {
				f, err := os.Create(target)
				if err != nil {
					return fail(err)
				}
				files = append(files, f)
				if err := setWriter(nio, fd, f); err != nil {
					return fail(err)
				}
			}
		case "<&":
			switch target {
			case "-":
				nio.in = eofReader{}
			case "0":
				// no-op
			default:
				return fail(fmt.Errorf("dup of input fd %q not supported", target))
			}
		default:
			return fail(fmt.Errorf("redirection %q not supported", r.Op))
		}
	}
	return nio, cleanup, nil
}

func setWriter(nio *IO, fd int, w io.Writer) error {
	switch fd {
	case 1:
		nio.out = w
	case 2:
		nio.err = w
	default:
		return fmt.Errorf("fd %d not supported", fd)
	}
	return nil
}

func getWriter(nio *IO, fd int) (io.Writer, error) {
	switch fd {
	case 1:
		return nio.out, nil
	case 2:
		return nio.err, nil
	}
	return nil, fmt.Errorf("fd %d not supported", fd)
}

// commandSubst runs src in a subshell and returns its captured output.
func (s *Shell) commandSubst(src string, sio *IO) (string, error) {
	prog, err := parseScript(src)
	if err != nil {
		if err == ErrIncomplete {
			err = fmt.Errorf("unexpected end of input")
		}
		return "", fmt.Errorf("command substitution: %v", err)
	}
	sub := s.clone()
	var buf strings.Builder
	cio := &IO{in: sio.in, out: &buf, err: sio.err}
	rerr := sub.runList(prog, cio)
	if rerr != nil {
		if ee, ok := rerr.(exitErr); ok {
			sub.status = ee.code
		} else if _, ok := rerr.(breakErr); !ok {
			if _, ok := rerr.(continueErr); !ok {
				if _, ok := rerr.(returnErr); !ok {
					return "", rerr
				}
			}
		}
	}
	s.substStatus = sub.status
	return strings.TrimRight(buf.String(), "\n"), nil
}
