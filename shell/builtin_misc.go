package shell

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

func init() {
	reg("seq", "print a sequence of numbers", biSeq)
	reg("sleep", "pause for a number of seconds", biSleep)
	reg("env", "print exported variables or run a command with them", biEnv)
	reg("date", "print the date and time", biDate)
	reg("which", "locate a command (builtins only)", biWhich)
}

func biSeq(s *Shell, sio *IO, args []string) int {
	first, incr, last := int64(1), int64(1), int64(1)
	parse := func(a string) (int64, bool) {
		n, err := strconv.ParseInt(a, 10, 64)
		return n, err == nil
	}
	var ok bool
	switch len(args) {
	case 1:
		last, ok = parse(args[0])
	case 2:
		if first, ok = parse(args[0]); ok {
			last, ok = parse(args[1])
		}
	case 3:
		if first, ok = parse(args[0]); ok {
			if incr, ok = parse(args[1]); ok {
				last, ok = parse(args[2])
			}
		}
	default:
		return errf(sio, "seq", "usage: seq [first [incr]] last")
	}
	if !ok || incr == 0 {
		return errf(sio, "seq", "invalid arguments")
	}
	if incr > 0 {
		for i := first; i <= last; i += incr {
			if _, err := fmt.Fprintln(sio.out, i); err != nil {
				return 0
			}
		}
	} else {
		for i := first; i >= last; i += incr {
			if _, err := fmt.Fprintln(sio.out, i); err != nil {
				return 0
			}
		}
	}
	return 0
}

func biSleep(s *Shell, sio *IO, args []string) int {
	if len(args) == 0 {
		return errf(sio, "sleep", "missing operand")
	}
	f, err := strconv.ParseFloat(args[0], 64)
	if err != nil || f < 0 {
		return errf(sio, "sleep", "%s: invalid time interval", args[0])
	}
	time.Sleep(time.Duration(f * float64(time.Second)))
	return 0
}

func biEnv(s *Shell, sio *IO, args []string) int {
	// leading NAME=value arguments set temporary variables
	var temps []Assign
	for len(args) > 0 {
		if name, val, ok := splitAssign(args[0]); ok {
			temps = append(temps, Assign{name, &Word{val}})
			args = args[1:]
			continue
		}
		break
	}
	if len(args) == 0 {
		names := make([]string, 0)
		for n := range s.exported {
			if _, ok := s.vars[n]; ok {
				names = append(names, n)
			}
		}
		sort.Strings(names)
		for _, n := range names {
			fmt.Fprintf(sio.out, "%s=%s\n", n, s.vars[n])
		}
		return 0
	}
	b := builtinTab[args[0]]
	if b == nil {
		return errf(sio, "env", "%s: command not found (external commands are disabled)", args[0])
	}
	var saved []struct {
		name string
		sv   savedVar
	}
	for _, t := range temps {
		old, ok := s.vars[t.Name]
		saved = append(saved, struct {
			name string
			sv   savedVar
		}{t.Name, savedVar{old, ok, s.exported[t.Name]}})
		s.setVar(t.Name, t.Value.Raw)
	}
	st := b.fn(s, sio, args[1:])
	for i := len(saved) - 1; i >= 0; i-- {
		if saved[i].sv.exists {
			s.vars[saved[i].name] = saved[i].sv.val
		} else {
			delete(s.vars, saved[i].name)
		}
	}
	return st
}

func biDate(s *Shell, sio *IO, args []string) int {
	type dateOpts struct {
		UTC bool `getopt:"-u use UTC"`
	}
	opts := &dateOpts{}
	rest, ok := parseFlags("date", opts, args, sio)
	if !ok {
		return 2
	}
	now := time.Now()
	if opts.UTC {
		now = now.UTC()
	}
	if len(rest) == 0 {
		fmt.Fprintln(sio.out, now.Format("Mon Jan  2 15:04:05 MST 2006"))
		return 0
	}
	fmtStr := rest[0]
	if !strings.HasPrefix(fmtStr, "+") {
		return errf(sio, "date", "format must start with '+'")
	}
	fmtStr = fmtStr[1:]
	var b strings.Builder
	for i := 0; i < len(fmtStr); i++ {
		c := fmtStr[i]
		if c != '%' || i+1 >= len(fmtStr) {
			b.WriteByte(c)
			continue
		}
		i++
		switch fmtStr[i] {
		case 'Y':
			b.WriteString(now.Format("2006"))
		case 'y':
			b.WriteString(now.Format("06"))
		case 'm':
			b.WriteString(now.Format("01"))
		case 'd':
			b.WriteString(now.Format("02"))
		case 'e':
			b.WriteString(now.Format("_2"))
		case 'H':
			b.WriteString(now.Format("15"))
		case 'M':
			b.WriteString(now.Format("04"))
		case 'S':
			b.WriteString(now.Format("05"))
		case 'a':
			b.WriteString(now.Format("Mon"))
		case 'A':
			b.WriteString(now.Format("Monday"))
		case 'b', 'h':
			b.WriteString(now.Format("Jan"))
		case 'B':
			b.WriteString(now.Format("January"))
		case 'T':
			b.WriteString(now.Format("15:04:05"))
		case 'D':
			b.WriteString(now.Format("01/02/06"))
		case 'F':
			b.WriteString(now.Format("2006-01-02"))
		case 'Z':
			b.WriteString(now.Format("MST"))
		case 'j':
			b.WriteString(fmt.Sprintf("%03d", now.YearDay()))
		case 's':
			b.WriteString(strconv.FormatInt(now.Unix(), 10))
		case 'N':
			b.WriteString(fmt.Sprintf("%09d", now.Nanosecond()))
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case '%':
			b.WriteByte('%')
		default:
			b.WriteByte('%')
			b.WriteByte(fmtStr[i])
		}
	}
	fmt.Fprintln(sio.out, b.String())
	return 0
}

func biWhich(s *Shell, sio *IO, args []string) int {
	status := 0
	for _, name := range args {
		if s.funcs[name] != nil || builtinTab[name] != nil {
			fmt.Fprintln(sio.out, name)
		} else {
			status = 1
		}
	}
	return status
}

// ---- test / [ ----

// biBracket is `[`: like test, but requires a closing ].
func biBracket(s *Shell, sio *IO, args []string) int {
	if len(args) == 0 || args[len(args)-1] != "]" {
		return errf(sio, "[", "missing ']'")
	}
	return biTest(s, sio, args[:len(args)-1])
}

func biTest(s *Shell, sio *IO, args []string) int {
	if len(args) == 0 {
		return 1
	}
	t := &testP{args: args}
	v, err := t.expr()
	if err != nil {
		return errf(sio, "test", "%v", err)
	}
	if t.pos < len(t.args) {
		errf(sio, "test", "unexpected %q", t.args[t.pos])
		return 2
	}
	if v {
		return 0
	}
	return 1
}

type testP struct {
	args []string
	pos  int
}

func (t *testP) peek() (string, bool) {
	if t.pos < len(t.args) {
		return t.args[t.pos], true
	}
	return "", false
}

func (t *testP) next() (string, bool) {
	a, ok := t.peek()
	if ok {
		t.pos++
	}
	return a, ok
}

func (t *testP) expr() (bool, error) {
	v, err := t.andExpr()
	if err != nil {
		return false, err
	}
	for {
		if a, ok := t.peek(); ok && a == "-o" {
			t.pos++
			r, err := t.andExpr()
			if err != nil {
				return false, err
			}
			v = v || r
			continue
		}
		return v, nil
	}
}

func (t *testP) andExpr() (bool, error) {
	v, err := t.notExpr()
	if err != nil {
		return false, err
	}
	for {
		if a, ok := t.peek(); ok && a == "-a" {
			t.pos++
			r, err := t.notExpr()
			if err != nil {
				return false, err
			}
			v = v && r
			continue
		}
		return v, nil
	}
}

func (t *testP) notExpr() (bool, error) {
	if a, ok := t.peek(); ok && a == "!" {
		t.pos++
		v, err := t.notExpr()
		return !v, err
	}
	return t.primary()
}

var unaryTestOps = map[string]bool{
	"-e": true, "-f": true, "-d": true, "-r": true, "-w": true, "-x": true,
	"-s": true, "-z": true, "-n": true, "-L": true, "-h": true, "-p": true,
	"-S": true, "-b": true, "-c": true, "-t": true,
}

var binaryTestOps = map[string]bool{
	"=": true, "==": true, "!=": true, "<": true, ">": true,
	"-eq": true, "-ne": true, "-lt": true, "-le": true, "-gt": true,
	"-ge": true, "-nt": true, "-ot": true, "-ef": true,
}

func (t *testP) primary() (bool, error) {
	a, ok := t.next()
	if !ok {
		return false, fmt.Errorf("missing argument")
	}
	if a == "(" {
		v, err := t.expr()
		if err != nil {
			return false, err
		}
		if c, ok := t.next(); !ok || c != ")" {
			return false, fmt.Errorf("expected ')'")
		}
		return v, nil
	}
	// binary operator?
	if op, ok := t.peek(); ok && binaryTestOps[op] {
		t.pos++
		b, ok := t.next()
		if !ok {
			return false, fmt.Errorf("missing argument after %q", op)
		}
		return testBinary(a, op, b)
	}
	if unaryTestOps[a] {
		b, ok := t.next()
		if !ok {
			return false, fmt.Errorf("missing argument after %q", a)
		}
		return testUnary(a, b)
	}
	return a != "", nil
}

func testUnary(op, arg string) (bool, error) {
	switch op {
	case "-z":
		return arg == "", nil
	case "-n":
		return arg != "", nil
	case "-t":
		return false, nil
	}
	fi, err := os.Stat(arg)
	li, lerr := os.Lstat(arg)
	switch op {
	case "-e":
		return err == nil, nil
	case "-f":
		return err == nil && fi.Mode().IsRegular(), nil
	case "-d":
		return err == nil && fi.IsDir(), nil
	case "-s":
		return err == nil && fi.Size() > 0, nil
	case "-L", "-h":
		return lerr == nil && li.Mode()&os.ModeSymlink != 0, nil
	case "-p":
		return err == nil && fi.Mode()&os.ModeNamedPipe != 0, nil
	case "-S":
		return err == nil && fi.Mode()&os.ModeSocket != 0, nil
	case "-b", "-c":
		if err != nil {
			return false, nil
		}
		isDev := fi.Mode()&os.ModeDevice != 0
		isChar := fi.Mode()&os.ModeCharDevice != 0
		if op == "-c" {
			return isChar, nil
		}
		return isDev && !isChar, nil
	case "-r", "-w", "-x":
		if err != nil {
			return false, nil
		}
		var bit os.FileMode
		switch op {
		case "-r":
			bit = 0444
		case "-w":
			bit = 0222
		case "-x":
			bit = 0111
		}
		return fi.Mode().Perm()&bit != 0, nil
	}
	return false, fmt.Errorf("unknown operator %q", op)
}

func testBinary(a, op, b string) (bool, error) {
	switch op {
	case "=", "==":
		return a == b, nil
	case "!=":
		return a != b, nil
	case "<":
		return a < b, nil
	case ">":
		return a > b, nil
	case "-nt", "-ot", "-ef":
		fa, ea := os.Stat(a)
		fb, eb := os.Stat(b)
		switch op {
		case "-nt":
			return ea == nil && (eb != nil || fa.ModTime().After(fb.ModTime())), nil
		case "-ot":
			return eb == nil && (ea != nil || fa.ModTime().Before(fb.ModTime())), nil
		default:
			return ea == nil && eb == nil && os.SameFile(fa, fb), nil
		}
	}
	x, errx := strconv.ParseInt(strings.TrimSpace(a), 10, 64)
	y, erry := strconv.ParseInt(strings.TrimSpace(b), 10, 64)
	if errx != nil || erry != nil {
		return false, fmt.Errorf("integer expression expected: %q %s %q", a, op, b)
	}
	switch op {
	case "-eq":
		return x == y, nil
	case "-ne":
		return x != y, nil
	case "-lt":
		return x < y, nil
	case "-le":
		return x <= y, nil
	case "-gt":
		return x > y, nil
	case "-ge":
		return x >= y, nil
	}
	return false, fmt.Errorf("unknown operator %q", op)
}
