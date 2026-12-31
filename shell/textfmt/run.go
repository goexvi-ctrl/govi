package textfmt

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"strconv"
)

const usage = `usage: fmt [-cmnps] [-d chars] [-l num] [-t num]
           [goal [maximum] | -width | -w width] [file ...]
  -c        center each line, and do nothing else
  -d chars  the characters that end a sentence (.?!)
  -l num    turn each num leading spaces into a tab (8; 0 for none)
  -m        keep mail headers apart
  -n        fill lines that begin with a dot too
  -p        allow a paragraph's first line its own indentation
  -s        collapse the spaces inside lines
  -t num    the input has a tab stop every num columns (8)
  -w width  the goal and the maximum in one
`

// The exit statuses, which are those of the macOS fmt except exitWrite.
const (
	exitOK    = 0
	exitWrite = 1  // the output could not be written
	exitUsage = 64 // the command line is wrong
	exitInput = 66 // an input file could not be read
)

var errHelp = errors.New("help")

// Run is the fmt command. args is its command line without the command name.
// It formats the files named there, or stdin if there are none, onto stdout,
// and returns the exit status.
//
// A file named "-" is stdin, as it is for the other commands of ish, though
// not for the macOS fmt.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	o, files, err := parseArgs(args)
	if err == errHelp {
		fmt.Fprint(stderr, usage)
		return exitOK
	}
	if err != nil {
		fmt.Fprintf(stderr, "fmt: %v\n", err)
		if errors.As(err, new(optionError)) {
			fmt.Fprint(stderr, usage)
		}
		return exitUsage
	}
	in := &input{stdin: stdin, stderr: stderr, names: files}
	if len(files) == 0 {
		in.names = []string{"-"}
	}
	if err := Format(stdout, in, o); err != nil {
		// In "fmt | head" the reader leaves early; that needs no message.
		if !errors.Is(err, io.ErrClosedPipe) {
			fmt.Fprintf(stderr, "fmt: %v\n", err)
		}
		return exitWrite
	}
	return in.status
}

// An optionError is a mistake that the list of options helps with.
type optionError string

func (e optionError) Error() string { return string(e) }

// parseArgs reads a command line. The options end at the first argument that
// is not one, or after "--". A width given by an option excludes a goal and
// a maximum, so after "-w 72" an argument that is a number names a file.
func parseArgs(args []string) (o Options, files []string, err error) {
	o = DefaultOptions()
	width := false
	setWidth := func(n int) { o.Goal, o.Max, width = n, n, true }

options:
	for len(args) > 0 {
		arg := args[0]
		if len(arg) < 2 || arg[0] != '-' {
			break
		}
		args = args[1:]
		if arg == "--" {
			break
		}
		if isNumber(arg[1:]) {
			n := number(arg[1:])
			if n == 0 {
				return o, nil, errors.New("width must be nonzero")
			}
			setWidth(n)
			continue
		}
		for i := 1; i < len(arg); i++ {
			switch arg[i] {
			case 'c':
				o.Center = true
			case 'm':
				o.Mail = true
			case 'n':
				o.Dots = true
			case 'p':
				o.Indented = true
			case 's':
				o.Squeeze = true
			case 'h':
				return o, nil, errHelp
			case 'd', 'l', 't', 'w':
				// The value is the rest of this argument or the next one.
				name, value := arg[i:i+1], arg[i+1:]
				if value == "" {
					if len(args) == 0 {
						return o, nil, optionError("option requires an argument -- " + name)
					}
					value, args = args[0], args[1:]
				}
				if err := setValue(&o, name, value, setWidth); err != nil {
					return o, nil, err
				}
				continue options
			default:
				return o, nil, optionError(fmt.Sprintf("illegal option -- %c", []rune(arg[i:])[0]))
			}
		}
	}

	if !width && len(args) > 0 && isNumber(args[0]) {
		o.Goal = number(args[0])
		o.Max = o.Goal + maxOverGoal
		args = args[1:]
		if len(args) > 0 && isNumber(args[0]) {
			o.Max = number(args[0])
			args = args[1:]
		}
	}
	return o, args, o.check()
}

// setValue applies one of the options that take a value.
func setValue(o *Options, name, value string, setWidth func(int)) error {
	n := number(value)
	switch name {
	case "d":
		o.SentenceEnds = value
	case "l":
		if n < 0 {
			return errors.New("output tab width must be non-negative")
		}
		o.OutputTab = n
	case "t":
		if n < 1 {
			return errors.New("tab width must be positive")
		}
		o.InputTab = n
	case "w":
		if n < 1 {
			return errors.New("width must be positive")
		}
		setWidth(n)
	}
	return nil
}

func isNumber(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// number returns the value of s, or -1 if it is not a number. One too large
// to matter as a length is cut down to math.MaxInt32.
func number(s string) int {
	if !isNumber(s) {
		return -1
	}
	n, err := strconv.Atoi(s)
	if err != nil || n > math.MaxInt32 {
		return math.MaxInt32
	}
	return n
}

// input reads the named files as one stream. A file that cannot be read is
// reported and skipped, and sets status.
type input struct {
	stdin  io.Reader
	stderr io.Writer
	names  []string // not opened yet
	name   string   // being read
	cur    io.Reader
	status int
}

func (in *input) Read(p []byte) (int, error) {
	for {
		if in.cur == nil {
			if len(in.names) == 0 {
				return 0, io.EOF
			}
			in.name, in.names = in.names[0], in.names[1:]
			if in.name == "-" {
				in.cur = in.stdin
			} else if f, err := os.Open(in.name); err != nil {
				in.fail(err)
				continue
			} else {
				in.cur = f
			}
		}
		n, err := in.cur.Read(p)
		if err != nil {
			if err != io.EOF {
				in.fail(err)
			}
			if in.name != "-" {
				in.cur.(*os.File).Close()
			}
			in.cur = nil
		}
		if n > 0 || len(p) == 0 {
			return n, nil
		}
	}
}

func (in *input) fail(err error) {
	in.status = exitInput
	name := in.name
	if name == "-" {
		name = "standard input"
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	fmt.Fprintf(in.stderr, "fmt: %s: %v\n", name, err)
}
