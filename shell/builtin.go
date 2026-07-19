package shell

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	getopt "github.com/pborman/getopt/v2"
	"github.com/pborman/options"
)

type builtinFn func(s *Shell, sio *IO, args []string) int

type builtinCmd struct {
	name string
	desc string
	fn   builtinFn
}

var builtinTab = map[string]*builtinCmd{}

func reg(name, desc string, fn builtinFn) {
	builtinTab[name] = &builtinCmd{name, desc, fn}
}

// parseFlags parses args for a builtin using github.com/pborman/options.
// opts is a pointer to an options struct with getopt tags. On error it
// prints usage to sio.err and returns ok=false.
func parseFlags(name string, opts interface{}, args []string, sio *IO) ([]string, bool) {
	set := getopt.New()
	if err := options.RegisterSet(name, opts, set); err != nil {
		fmt.Fprintf(sio.err, "%s: %v\n", name, err)
		return nil, false
	}
	if err := set.Getopt(append([]string{name}, args...), nil); err != nil {
		fmt.Fprintf(sio.err, "%s: %v\n", name, err)
		set.PrintUsage(sio.err)
		return nil, false
	}
	return set.Args(), true
}

func errf(sio *IO, name, format string, args ...interface{}) int {
	fmt.Fprintf(sio.err, "%s: %s\n", name, fmt.Sprintf(format, args...))
	return 1
}

func init() {
	reg("true", "return success", func(s *Shell, sio *IO, args []string) int { return 0 })
	reg(":", "null command", func(s *Shell, sio *IO, args []string) int { return 0 })
	reg("false", "return failure", func(s *Shell, sio *IO, args []string) int { return 1 })

	reg("echo", "write arguments to standard output", biEcho)
	reg("printf", "formatted output", biPrintf)
	reg("exit", "exit the shell", biExit)
	reg("return", "return from a function or sourced script", biReturn)
	reg("break", "exit a for/while/until loop", biBreak)
	reg("continue", "continue the next loop iteration", biContinue)
	reg("shift", "shift positional parameters", biShift)
	reg("set", "set shell options or positional parameters", biSet)
	reg("export", "export variables to the environment", biExport)
	reg("readonly", "mark variables read-only (accepted, not enforced)", biExport)
	reg("unset", "unset variables or functions", biUnset)
	reg("local", "declare function-local variables", biLocal)
	reg("typeset", "declare function-local variables", biLocal)
	reg("read", "read a line into variables", biRead)
	reg("eval", "evaluate arguments as a command", biEval)
	reg("source", "run a script in the current shell", biSource)
	reg(".", "run a script in the current shell", biSource)
	reg("test", "evaluate a conditional expression", biTest)
	reg("[", "evaluate a conditional expression", biBracket)
	reg("type", "describe a command name", biType)
	reg("command", "run a builtin, bypassing functions", biCommand)
	reg("exec", "apply redirections to the shell (no external exec)", biExec)
	reg("trap", "set the EXIT trap", biTrap)
	reg("wait", "wait for background jobs", biWait)
	reg("umask", "set the file creation mask", biUmask)
	reg("getopts", "parse positional parameters as options", biGetopts)
	reg("help", "list builtin commands", biHelp)
}

func biEcho(s *Shell, sio *IO, args []string) int {
	newline, escapes := true, false
	for len(args) > 0 {
		switch args[0] {
		case "-n":
			newline = false
		case "-e":
			escapes = true
		case "-E":
			escapes = false
		case "-ne", "-en":
			newline = false
			escapes = true
		default:
			goto done
		}
		args = args[1:]
	}
done:
	out := strings.Join(args, " ")
	stop := false
	if escapes {
		out, stop = expandEscapes(out)
	}
	if newline && !stop {
		out += "\n"
	}
	fmt.Fprint(sio.out, out)
	return 0
}

// expandEscapes processes backslash escapes for echo -e and printf %b.
// The bool result is true if \c was seen (suppress further output).
func expandEscapes(s string) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case 'a':
			b.WriteByte(7)
		case 'b':
			b.WriteByte(8)
		case 'f':
			b.WriteByte(12)
		case 'v':
			b.WriteByte(11)
		case 'e':
			b.WriteByte(27)
		case '\\':
			b.WriteByte('\\')
		case 'c':
			return b.String(), true
		case '0':
			n, ln := 0, 0
			for i+1 < len(s) && ln < 3 && s[i+1] >= '0' && s[i+1] <= '7' {
				n = n*8 + int(s[i+1]-'0')
				i++
				ln++
			}
			b.WriteByte(byte(n))
		case 'x':
			n, ln := 0, 0
			for i+1 < len(s) && ln < 2 && isHex(s[i+1]) {
				n = n*16 + hexVal(s[i+1])
				i++
				ln++
			}
			if ln > 0 {
				b.WriteByte(byte(n))
			} else {
				b.WriteString(`\x`)
			}
		default:
			b.WriteByte('\\')
			b.WriteByte(s[i])
		}
	}
	return b.String(), false
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	default:
		return int(c-'A') + 10
	}
}

func biPrintf(s *Shell, sio *IO, args []string) int {
	if len(args) == 0 {
		return errf(sio, "printf", "usage: printf format [arguments...]")
	}
	format := args[0]
	args = args[1:]
	for {
		used, out := formatOnce(format, args)
		fmt.Fprint(sio.out, out)
		if used == 0 || used >= len(args) {
			break
		}
		args = args[used:]
	}
	return 0
}

// formatOnce applies the format once, returning how many args were consumed.
func formatOnce(format string, args []string) (int, string) {
	var b strings.Builder
	ai := 0
	nextArg := func() string {
		if ai < len(args) {
			a := args[ai]
			ai++
			return a
		}
		return ""
	}
	i := 0
	for i < len(format) {
		c := format[i]
		if c == '\\' && i+1 < len(format) {
			seg, stop := expandEscapes(format[i : i+2])
			b.WriteString(seg)
			if stop {
				return ai, b.String()
			}
			i += 2
			continue
		}
		if c != '%' {
			b.WriteByte(c)
			i++
			continue
		}
		if i+1 < len(format) && format[i+1] == '%' {
			b.WriteByte('%')
			i += 2
			continue
		}
		// parse %[flags][width][.prec]conv
		j := i + 1
		for j < len(format) && strings.IndexByte("-+ 0#", format[j]) >= 0 {
			j++
		}
		for j < len(format) && format[j] >= '0' && format[j] <= '9' {
			j++
		}
		if j < len(format) && format[j] == '.' {
			j++
			for j < len(format) && format[j] >= '0' && format[j] <= '9' {
				j++
			}
		}
		if j >= len(format) {
			b.WriteByte('%')
			i++
			continue
		}
		spec := format[i : j+1]
		conv := format[j]
		arg := ""
		switch conv {
		case 'd', 'i', 'o', 'u', 'x', 'X', 'c', 's', 'b', 'e', 'E', 'f', 'g', 'G':
			arg = nextArg()
		}
		switch conv {
		case 'd', 'i', 'u':
			n, _ := strconv.ParseInt(strings.TrimSpace(arg), 0, 64)
			fmt.Fprintf(&b, spec[:len(spec)-1]+"d", n)
		case 'o', 'x', 'X':
			n, _ := strconv.ParseInt(strings.TrimSpace(arg), 0, 64)
			fmt.Fprintf(&b, spec[:len(spec)-1]+string(conv), n)
		case 'e', 'E', 'f', 'g', 'G':
			f, _ := strconv.ParseFloat(strings.TrimSpace(arg), 64)
			fmt.Fprintf(&b, spec, f)
		case 'c':
			if arg != "" {
				b.WriteByte(arg[0])
			}
		case 'b':
			seg, stop := expandEscapes(arg)
			b.WriteString(seg)
			if stop {
				return ai, b.String()
			}
		case 's':
			fmt.Fprintf(&b, spec, arg)
		default:
			b.WriteString(spec)
		}
		i = j + 1
	}
	return ai, b.String()
}

func biExit(s *Shell, sio *IO, args []string) int {
	code := s.status
	if len(args) > 0 {
		if n, err := strconv.Atoi(args[0]); err == nil {
			code = n & 0xff
		}
	}
	panic(exitErr{code})
}

func biReturn(s *Shell, sio *IO, args []string) int {
	code := s.status
	if len(args) > 0 {
		if n, err := strconv.Atoi(args[0]); err == nil {
			code = n & 0xff
		}
	}
	panic(returnErr{code})
}

func biBreak(s *Shell, sio *IO, args []string) int {
	n := 1
	if len(args) > 0 {
		if v, err := strconv.Atoi(args[0]); err == nil && v > 0 {
			n = v
		}
	}
	if s.loopDepth == 0 {
		return 0
	}
	panic(breakErr{n})
}

func biContinue(s *Shell, sio *IO, args []string) int {
	n := 1
	if len(args) > 0 {
		if v, err := strconv.Atoi(args[0]); err == nil && v > 0 {
			n = v
		}
	}
	if s.loopDepth == 0 {
		return 0
	}
	panic(continueErr{n})
}

func biShift(s *Shell, sio *IO, args []string) int {
	n := 1
	if len(args) > 0 {
		v, err := strconv.Atoi(args[0])
		if err != nil || v < 0 {
			return errf(sio, "shift", "bad count %q", args[0])
		}
		n = v
	}
	if n > len(s.params) {
		return errf(sio, "shift", "shift count out of range")
	}
	s.params = s.params[n:]
	return 0
}

func biSet(s *Shell, sio *IO, args []string) int {
	if len(args) == 0 {
		names := make([]string, 0, len(s.vars))
		for n := range s.vars {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			fmt.Fprintf(sio.out, "%s=%s\n", n, quoteVal(s.vars[n]))
		}
		return 0
	}
	i := 0
	for ; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			i++
			break
		}
		if len(a) >= 2 && (a[0] == '-' || a[0] == '+') {
			on := a[0] == '-'
			ok := true
			for _, c := range a[1:] {
				switch c {
				case 'e':
					s.opts.errexit = on
				case 'x':
					s.opts.xtrace = on
				case 'u':
					s.opts.nounset = on
				case 'f':
					s.opts.noglob = on
				default:
					errf(sio, "set", "unknown option %q", a)
					ok = false
				}
			}
			if !ok {
				return 1
			}
			continue
		}
		break
	}
	if i < len(args) || (i > 0 && args[i-1] == "--") {
		s.params = append([]string(nil), args[i:]...)
	}
	return 0
}

func quoteVal(v string) string {
	if v == "" || strings.ContainsAny(v, " \t\n'\"\\$`*?[](){};&|<>~#") {
		return "'" + strings.ReplaceAll(v, "'", `'\''`) + "'"
	}
	return v
}

func biExport(s *Shell, sio *IO, args []string) int {
	type exportOpts struct {
		Print bool `getopt:"-p print exported variables"`
	}
	opts := &exportOpts{}
	rest, ok := parseFlags("export", opts, args, sio)
	if !ok {
		return 2
	}
	if opts.Print || len(rest) == 0 {
		names := make([]string, 0)
		for n := range s.exported {
			if _, ok := s.vars[n]; ok {
				names = append(names, n)
			}
		}
		sort.Strings(names)
		for _, n := range names {
			fmt.Fprintf(sio.out, "export %s=%s\n", n, quoteVal(s.vars[n]))
		}
		return 0
	}
	status := 0
	for _, a := range rest {
		name, val := a, ""
		hasVal := false
		if eq := strings.IndexByte(a, '='); eq >= 0 {
			name, val = a[:eq], a[eq+1:]
			hasVal = true
		}
		if !validName(name) {
			status = errf(sio, "export", "%q: not a valid name", name)
			continue
		}
		if hasVal {
			s.setVar(name, val)
		} else if _, ok := s.vars[name]; !ok {
			s.vars[name] = ""
		}
		s.exported[name] = true
	}
	return status
}

func biUnset(s *Shell, sio *IO, args []string) int {
	type unsetOpts struct {
		Var  bool `getopt:"-v unset variables"`
		Func bool `getopt:"-f unset functions"`
	}
	opts := &unsetOpts{}
	rest, ok := parseFlags("unset", opts, args, sio)
	if !ok {
		return 2
	}
	for _, name := range rest {
		if opts.Func {
			delete(s.funcs, name)
		} else {
			s.unsetVar(name)
			if !opts.Var {
				delete(s.funcs, name)
			}
		}
	}
	return 0
}

func biLocal(s *Shell, sio *IO, args []string) int {
	if len(s.frames) == 0 {
		return errf(sio, "local", "can only be used in a function")
	}
	fr := s.frames[len(s.frames)-1]
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			continue // ignore typeset flags
		}
		name, val := a, ""
		hasVal := false
		if eq := strings.IndexByte(a, '='); eq >= 0 {
			name, val = a[:eq], a[eq+1:]
			hasVal = true
		}
		if !validName(name) {
			return errf(sio, "local", "%q: not a valid name", name)
		}
		if _, saved := fr[name]; !saved {
			old, ok := s.vars[name]
			fr[name] = savedVar{old, ok, s.exported[name]}
		}
		if hasVal {
			s.setVar(name, val)
		} else {
			s.setVar(name, "")
		}
	}
	return 0
}

func biRead(s *Shell, sio *IO, args []string) int {
	type readOpts struct {
		Raw    bool   `getopt:"-r do not treat backslash specially"`
		Prompt string `getopt:"-p=PROMPT print PROMPT before reading"`
	}
	opts := &readOpts{}
	rest, ok := parseFlags("read", opts, args, sio)
	if !ok {
		return 2
	}
	if opts.Prompt != "" {
		fmt.Fprint(sio.err, opts.Prompt)
	}
	var line string
	var err error
	for {
		var part string
		part, err = readLine(sio.in)
		line += part
		if !opts.Raw && strings.HasSuffix(part, "\\") && !strings.HasSuffix(part, "\\\\") && err == nil {
			line = line[:len(line)-1]
			continue
		}
		break
	}
	if !opts.Raw {
		var b strings.Builder
		for i := 0; i < len(line); i++ {
			if line[i] == '\\' && i+1 < len(line) {
				i++
			}
			b.WriteByte(line[i])
		}
		line = b.String()
	}
	if len(rest) == 0 {
		rest = []string{"REPLY"}
	}
	fields := splitIFSN(line, s.ifs(), len(rest))
	for i, name := range rest {
		if !validName(name) {
			return errf(sio, "read", "%q: not a valid name", name)
		}
		if i < len(fields) {
			s.setVar(name, fields[i])
		} else {
			s.setVar(name, "")
		}
	}
	if err == io.EOF && line == "" {
		return 1
	}
	return 0
}

// splitIFSN splits line into at most n fields; the last field receives the
// remainder of the line (with leading/trailing IFS whitespace trimmed).
func splitIFSN(line, ifs string, n int) []string {
	ws := ""
	for _, r := range ifs {
		if r == ' ' || r == '\t' || r == '\n' {
			ws += string(r)
		}
	}
	trim := func(s string) string {
		return strings.Trim(s, ws)
	}
	if n <= 1 {
		return []string{trim(line)}
	}
	var out []string
	rest := line
	for len(out) < n-1 {
		rest = strings.TrimLeft(rest, ws)
		if rest == "" {
			break
		}
		idx := strings.IndexAny(rest, ifs)
		if idx < 0 {
			out = append(out, rest)
			rest = ""
			break
		}
		out = append(out, rest[:idx])
		rest = rest[idx+1:]
	}
	rest = trim(rest)
	if rest != "" || len(out) < n {
		if len(out) == n-1 && rest != "" {
			out = append(out, rest)
		} else if rest != "" {
			out = append(out, rest)
		}
	}
	return out
}

func biEval(s *Shell, sio *IO, args []string) int {
	src := strings.Join(args, " ")
	if strings.TrimSpace(src) == "" {
		return 0
	}
	prog, err := parseScript(src)
	if err != nil {
		return errf(sio, "eval", "%v", err)
	}
	if rerr := s.runList(prog, sio); rerr != nil {
		panic(rerr)
	}
	return s.status
}

func biSource(s *Shell, sio *IO, args []string) int {
	if len(args) == 0 {
		return errf(sio, ".", "filename argument required")
	}
	data, err := readFileString(args[0])
	if err != nil {
		return errf(sio, ".", "%v", err)
	}
	prog, perr := parseScript(data)
	if perr != nil {
		return errf(sio, ".", "%s: %v", args[0], perr)
	}
	oldParams := s.params
	if len(args) > 1 {
		s.params = args[1:]
	}
	rerr := s.runList(prog, sio)
	s.params = oldParams
	if rerr != nil {
		if re, ok := rerr.(returnErr); ok {
			return re.code
		}
		panic(rerr)
	}
	return s.status
}

func biType(s *Shell, sio *IO, args []string) int {
	status := 0
	for _, name := range args {
		switch {
		case s.funcs[name] != nil:
			fmt.Fprintf(sio.out, "%s is a function\n", name)
		case builtinTab[name] != nil:
			fmt.Fprintf(sio.out, "%s is a shell builtin\n", name)
		default:
			fmt.Fprintf(sio.err, "%s: not found\n", name)
			status = 1
		}
	}
	return status
}

func biCommand(s *Shell, sio *IO, args []string) int {
	type cmdOpts struct {
		Verbose bool `getopt:"-v print a description of the command"`
	}
	opts := &cmdOpts{}
	rest, ok := parseFlags("command", opts, args, sio)
	if !ok {
		return 2
	}
	if opts.Verbose {
		status := 0
		for _, name := range rest {
			if s.funcs[name] != nil || builtinTab[name] != nil {
				fmt.Fprintln(sio.out, name)
			} else {
				status = 1
			}
		}
		return status
	}
	if len(rest) == 0 {
		return 0
	}
	if b := builtinTab[rest[0]]; b != nil {
		return b.fn(s, sio, rest[1:])
	}
	return errf(sio, "command", "%s: command not found (external commands are disabled)", rest[0])
}

func biExec(s *Shell, sio *IO, args []string) int {
	if len(args) > 0 {
		fmt.Fprintf(sio.err, "exec: %s: external command execution is disabled in this shell\n", args[0])
		return 127
	}
	if s.curBase != nil {
		*s.curBase = *sio
		s.execSwap = true
	}
	return 0
}

func biTrap(s *Shell, sio *IO, args []string) int {
	if len(args) == 0 {
		for sig, cmd := range s.traps {
			fmt.Fprintf(sio.out, "trap -- %s %s\n", quoteVal(cmd), sig)
		}
		return 0
	}
	action := args[0]
	for _, sig := range args[1:] {
		sig = strings.ToUpper(strings.TrimPrefix(sig, "SIG"))
		if sig == "0" {
			sig = "EXIT"
		}
		if action == "-" {
			delete(s.traps, sig)
		} else {
			s.traps[sig] = action
		}
	}
	return 0
}

func biWait(s *Shell, sio *IO, args []string) int {
	s.bgWG.Wait()
	return 0
}

func biHelp(s *Shell, sio *IO, args []string) int {
	names := make([]string, 0, len(builtinTab))
	for n := range builtinTab {
		names = append(names, n)
	}
	sort.Strings(names)
	fmt.Fprintln(sio.out, "ish: a builtin-only shell (external commands are disabled)")
	for _, n := range names {
		fmt.Fprintf(sio.out, "  %-10s %s\n", n, builtinTab[n].desc)
	}
	return 0
}

func biGetopts(s *Shell, sio *IO, args []string) int {
	if len(args) < 2 {
		return errf(sio, "getopts", "usage: getopts optstring name [args...]")
	}
	optstring, name := args[0], args[1]
	params := s.params
	if len(args) > 2 {
		params = args[2:]
	}
	silent := strings.HasPrefix(optstring, ":")
	if silent {
		optstring = optstring[1:]
	}
	optind := 1
	if v, ok := s.getVar("OPTIND"); ok {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			optind = n
		}
	}
	if optind != s.optIndex {
		s.optIndex = optind
		s.optSub = 0
	}
	done := func() int {
		s.setVar("OPTIND", strconv.Itoa(s.optIndex))
		s.unsetVar("OPTARG")
		s.setVar(name, "?")
		return 1
	}
	if s.optIndex > len(params) {
		return done()
	}
	arg := params[s.optIndex-1]
	if s.optSub == 0 {
		if arg == "--" {
			s.optIndex++
			return done()
		}
		if len(arg) < 2 || arg[0] != '-' {
			return done()
		}
		s.optSub = 1
	}
	c := arg[s.optSub]
	s.optSub++
	if s.optSub >= len(arg) {
		s.optIndex++
		s.optSub = 0
	}
	idx := strings.IndexByte(optstring, c)
	if c == ':' || idx < 0 {
		if silent {
			s.setVar(name, "?")
			s.setVar("OPTARG", string(c))
		} else {
			s.setVar(name, "?")
			s.unsetVar("OPTARG")
			fmt.Fprintf(sio.err, "%s: illegal option -- %c\n", s.name0, c)
		}
		s.setVar("OPTIND", strconv.Itoa(s.optIndex))
		return 0
	}
	if idx+1 < len(optstring) && optstring[idx+1] == ':' {
		// option takes an argument
		var optarg string
		if s.optSub != 0 {
			optarg = arg[s.optSub:]
			s.optIndex++
			s.optSub = 0
		} else if s.optIndex <= len(params) {
			optarg = params[s.optIndex-1]
			s.optIndex++
		} else {
			if silent {
				s.setVar(name, ":")
				s.setVar("OPTARG", string(c))
			} else {
				s.setVar(name, "?")
				fmt.Fprintf(sio.err, "%s: option requires an argument -- %c\n", s.name0, c)
			}
			s.setVar("OPTIND", strconv.Itoa(s.optIndex))
			return 0
		}
		s.setVar("OPTARG", optarg)
	} else {
		s.unsetVar("OPTARG")
	}
	s.setVar(name, string(c))
	s.setVar("OPTIND", strconv.Itoa(s.optIndex))
	return 0
}
