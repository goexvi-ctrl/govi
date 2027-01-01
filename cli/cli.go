// Package cli is the govi command: its options, the startup files, ex batch
// mode, and the wiring of the engine to the terminal frontend. cmd/govi is this
// and nothing else.
package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pborman/getopt/v2"
	"github.com/pborman/options"
	"golang.org/x/term"

	"govi/engine"
	tcellfe "govi/frontend/tcell"
)

// cliOptions declares govi's flags for pborman/options, giving traditional
// getopt(3) behavior: short flags combine (-Gs), -- ends option parsing, and
// parsing stops at the first non-option argument. The set matches nvi's
// (common/main.c) except -s, which nvi spells as ex batch mode and govi as
// skip-startup, plus -N (no look for recovery files on open) and the -g/-G
// GUI extensions.
type cliOptions struct {
	Help       bool    `getopt:"--help -h display this help and exit"`
	Commands   cmdList `getopt:"-c=command run the ex command once the file is loaded (+command also works)"`
	Ex         bool    `getopt:"-e start in ex mode (as if invoked as ex)"`
	NoSnap     bool    `getopt:"-F historic no-snapshot option; not supported"`
	GUI        bool    `getopt:"-g open the files in the GoVi.app GUI instead of the terminal"`
	GUIWait    bool    `getopt:"-G like -g, and block until the tabs/windows for these files are closed"`
	Lisp       bool    `getopt:"-l set the showmatch option (and lisp, which is inert here as in nvi)"`
	NoRecCheck bool    `getopt:"-N do not look for recovery files when opening files (-r and :recover still work; not with -g/-G)"`
	Readonly   bool    `getopt:"-R set the readonly option (also: invoked as view/nview/goview)"`
	Recover    bool    `getopt:"-r recover the named file from a recovery file"`
	NoStartup  bool    `getopt:"-n do not read startup files or EXINIT/NEXINIT"`
	Secure     bool    `getopt:"-S set the secure option: shell access disabled"`
	Silent     bool    `getopt:"-s ex batch mode: run the ex commands on standard input (ex only; implied when stdin is not a terminal)"`
	Tag        string  `getopt:"-t=tag start editing at the tag"`
	Vi         bool    `getopt:"-v start in vi mode (overrides an ex program name; the last of -e and -v wins)"`
	Window     string  `getopt:"-w=size set the window option to size lines"`
}

// cmdList is the -c option's value: each -c (or +cmd) argument kept whole.
// A plain []string option splits its value on commas, which refused any
// command with an address range or a comma in a pattern (D317); nvi takes
// the argument as given.
type cmdList []string

// Set implements getopt.Value. getopt also calls Set to reset an option to
// its default (the option then counts as unseen); that empties the list.
func (c *cmdList) Set(value string, opt getopt.Option) error {
	if opt != nil && !opt.Seen() {
		*c = nil
		return nil
	}
	*c = append(*c, value)
	return nil
}

// String implements getopt.Value.
func (c *cmdList) String() string { return strings.Join(*c, " ") }

// editorHost is the terminal frontend run() drives. Tests substitute a
// simulation screen via newEditorFrontend.
type editorHost interface {
	engine.Frontend
	Close()
	Attach(*engine.Engine)
	Run()
}

var (
	newEditorFrontend = func() (editorHost, error) {
		return tcellfe.New()
	}
	runEditor = func(fe editorHost) {
		fe.Run()
	}
	launchGUI = runGUI
)

// Main runs the govi command with the arguments and on the terminal of the
// process, and returns its exit code.
func Main() int {
	engine.TuneGC()
	return run(os.Args[1:])
}

// run is Main with the arguments given; it returns the exit code.
func run(args []string) int {
	// nvi G_SCRIPTED is !isatty(stdin) (cl/cl_main.c), independent of -s.
	scripted := !term.IsTerminal(int(os.Stdin.Fd()))
	getoptName = os.Args[0]
	// The program name in messages is argv[0]'s base name, as nvi's
	// gs_init sets gp->progname: "ex: No files to recover" through an ex
	// link (D192).
	return runIO(filepath.Base(os.Args[0]), args, scripted, os.Stdin, os.Stdout, os.Stderr)
}

// progName is the program name for messages outside runIO: argv[0]'s base
// name (nvi gs_init).
func progName() string { return filepath.Base(os.Args[0]) }

// getoptName is the name getopt(3) starts its errors with: argv[0] as given
// ("./ex: illegal option -- Z"), as the C library's getopt nvi calls does.
// Empty (tests), the program name is used.
var getoptName string

// exProgname reports whether the program name selects ex mode, the way nvi
// keys SC_EX off argv[0] being ex or nex; goex is govi's spelling.
func exProgname(progname string) bool {
	return progname == "ex" || progname == "nex" || progname == "goex"
}

// viewProgname reports whether the program name selects the readonly option,
// as nvi does for view and nview; goview is govi's spelling.
func viewProgname(progname string) bool {
	return progname == "view" || progname == "nview" || progname == "goview"
}

// obsArgs rewrites historic vi arguments getopt cannot parse (nvi
// v_obsolete): "+" becomes -c$ (start at the last line) and "+cmd" becomes
// -ccmd, and a bare "-" becomes -s (historic ex batch mode). Rewriting stops
// at "--" so a file named "+foo" stays reachable, and skips the argument of
// -c/-t/-w so it is not mistaken for a +command.
func obsArgs(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			return append(out, args[i:]...)
		case a == "-":
			out = append(out, "-s")
		case a == "+":
			out = append(out, "-c$")
		case strings.HasPrefix(a, "+"):
			out = append(out, "-c"+a[1:])
		default:
			out = append(out, a)
			if (a == "-c" || a == "-t" || a == "-w") && i+1 < len(args) {
				i++
				out = append(out, args[i])
			}
		}
	}
	return out
}

// usageText is nvi's short usage (cl/cl_funcs.c cl_usage), printed after a
// command-line error, with govi's own flags (-N, -n, -g, -G, -h) added.
const usageText = `usage: ex [-eFNnRrSsv] [-c command] [-t tag] [-w size] [file ...]
usage: vi [-eFGghlNnRrSv] [-c command] [-t tag] [-w size] [file ...]
`

// scanFlags walks the option arguments the way getopt(3) does and reports
// what pborman/options does not keep: which of -e and -v came last (nvi
// common/main.c: each one clears the other, so the last wins; 0 if neither)
// and how many -t options there were.
func scanFlags(args []string) (mode byte, tags int) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" || len(a) < 2 || a[0] != '-' {
			break
		}
		for j := 1; j < len(a); j++ {
			switch c := a[j]; c {
			case 'e', 'v':
				mode = c
			case 'c', 't', 'w':
				if c == 't' {
					tags++
				}
				if j == len(a)-1 {
					i++ // the argument is the next word
				}
				j = len(a)
			}
		}
	}
	return mode, tags
}

// getoptMessage renders a pborman/getopt error in the words of the BSD
// getopt(3) nvi uses.
func getoptMessage(err error) string {
	var ge *getopt.Error
	if errors.As(err, &ge) {
		name := strings.TrimPrefix(ge.Name, "-")
		switch ge.ErrorCode {
		case getopt.UnknownOption:
			return "illegal option -- " + name
		case getopt.MissingParameter:
			return "option requires an argument -- " + name
		}
	}
	return err.Error()
}

// windowArg checks a -w size the way nvi's opts_set checks "window=size":
// digits, optionally followed by blanks. The second result is nvi's error
// message for anything else; nvi starts anyway and shows it (D180).
func windowArg(val string) (int, string) {
	illegal := fmt.Sprintf("set: window option: %s is an illegal number", val)
	end := 0
	for end < len(val) && val[end] >= '0' && val[end] <= '9' {
		end++
	}
	if end == 0 || strings.TrimLeft(val[end:], " \t") != "" {
		return 0, illegal
	}
	n, err := strconv.Atoi(val[:end])
	if err != nil {
		return 0, fmt.Sprintf("set: window option: %s: value overflow", val)
	}
	return n, ""
}

func runIO(progname string, args []string, scripted bool, stdin io.Reader, stdout, stderr io.Writer) int {
	return runOn(nil, progname, args, scripted, stdin, stdout, stderr)
}

// runOn is runIO in the program h, or for the command govi if h is nil.
func runOn(h *Host, progname string, args []string, scripted bool, stdin io.Reader, stdout, stderr io.Writer) int {
	vopts, set := options.RegisterNew(progname, &cliOptions{})
	opts := vopts.(*cliOptions)
	set.SetParameters("[file ...]")
	args = obsArgs(args)
	// nvi (common/main.c) exits 1 on every command-line error, with getopt's
	// message and the short usage for a bad option.
	if err := set.Getopt(append([]string{progname}, args...), nil); err != nil {
		name := progname
		if h == nil && getoptName != "" {
			name = getoptName
		}
		fmt.Fprintf(stderr, "%s: %s\n", name, getoptMessage(err))
		fmt.Fprint(stderr, usageText)
		return 1
	}
	if opts.Help {
		set.PrintUsage(stdout)
		return 0
	}
	if opts.NoSnap {
		fmt.Fprintf(stderr, "%s: -F option no longer supported.\n", progname)
	}
	lastMode, nTags := scanFlags(args)
	if len(opts.Commands) > 1 {
		fmt.Fprintf(stderr, "%s: only one -c command may be specified.\n", progname)
		return 1
	}
	if opts.Recover && opts.Tag != "" {
		fmt.Fprintf(stderr, "%s: only one of -r and -t may be specified.\n", progname)
		return 1
	}
	if nTags > 1 {
		fmt.Fprintf(stderr, "%s: only one tag file may be specified.\n", progname)
		return 1
	}

	if h != nil && (opts.GUI || opts.GUIWait) {
		fmt.Fprintf(stderr, "%s: -g and -G are not supported here.\n", progname)
		return 1
	}
	if opts.GUI || opts.GUIWait {
		return launchGUI(opts.NoStartup, opts.GUIWait, set.Args())
	}

	// Ex silent mode (nvi -s, or ex whose stdin is not a terminal) turns
	// autoprint, prompt, verbose and warn off. Stdin not being a terminal
	// is a script (nvi G_SCRIPTED): the ex commands run headlessly, errors
	// are "script, N:" and the first failure exits 1. -s typed at a
	// terminal is silent only, on the real ex screen (D485). -s in vi
	// mode is an error. Vi with a redirected stdin is not silent, but a
	// later Q reads that stdin as a script.
	exMode := exProgname(progname)
	switch lastMode {
	case 'e':
		exMode = true
	case 'v':
		exMode = false
	}
	if opts.Silent && !exMode {
		fmt.Fprintf(stderr, "%s: -s option is only applicable to ex.\n", progname)
		return 1
	}
	batch := exMode && scripted
	if h != nil {
		scripted = batch // Q reads the terminal
	}

	var fe editorHost
	if batch {
		fe = nullHost{host: h, stdin: stdin, stdout: stdout, stderr: stderr}
	} else {
		var err error
		fe, err = h.newFrontend()
		if err != nil {
			fmt.Fprintf(stderr, "%s: cannot initialize terminal: %v\n", progname, err)
			return 1
		}
	}
	defer fe.Close()

	eng := engine.New(fe, engine.Options{LookupEnv: h.lookupEnv})
	fe.Attach(eng)
	h.setUp(eng)
	if opts.NoRecCheck {
		eng.SetRecoveryCheck(false)
	}
	// Until the editor's own signal handling starts (Run), a ^C stops what
	// the engine is doing instead of killing the editor: the look for
	// recovery files when the files named here are opened, which says so
	// when it is slow ("Looking for recovery files; ^C to stop"). A batch
	// script is ended by a ^C as before; it does not look.
	stopIntr := func() {}
	if !batch || h != nil {
		stopIntr = h.catchInterrupts(eng)
	}
	defer func() { stopIntr() }()
	if batch {
		// With no screen, the size comes from standard error's terminal,
		// $TERM's terminfo entry or 24x80, overridden by LINES and COLUMNS,
		// as in nvi (cl_ssize) (D305).
		eng.SetExSize(batchSize(h.size(stderr), terminfoSize, h.lookupEnv))
		eng.SetBatchMode()
	} else {
		// The screen starts later. lines and columns are the terminal's
		// size now, as nvi's opts_init reads it before EXINIT and -c
		// (D356). What those commands write is cut to that width (D344).
		rows, cols := batchSize(h.size(stderr), terminfoSize, h.lookupEnv)
		eng.SetStartupSize(rows, cols)
		eng.SetStartupCols(cols)
		// -s at a terminal: silent options, real ex screen (D485).
		if opts.Silent {
			eng.SetExSilent()
		}
	}
	if scripted {
		// G_SCRIPTED even in vi: Q then reads stdin as a script (D485).
		eng.SetScripted()
	}
	// :gui hands the live session (unwritten changes, undo history, marks,
	// registers and all) to GoVi.app. Off macOS guiHandoff is nil and :gui says
	// so instead.
	if h == nil {
		eng.SetGUIHandoff(guiHandoff)
	}
	defer eng.Close()

	// Option-setting flags apply before the startup files are read, matching
	// nvi's opts_init-then-exrc order. The option names are fixed, so these
	// cannot fail.
	if opts.Lisp {
		// lisp and showmatch, and lisp's "not implemented" message. It
		// goes on the terminal's last row now, ahead of all other startup
		// output; the vi screen covers it, and it is seen again after :q,
		// Q or a :! command (D247). For a script it is the first line of
		// output, with -s too (D556).
		m := eng.SetLispArg()
		if batch {
			fmt.Fprintln(stdout, m.Text)
		} else {
			h.terminal().WriteStartupLines(stdout, eng.IntOption("lines"), []engine.ExLine{m})
		}
	}
	if opts.Readonly || viewProgname(progname) {
		_ = eng.RunEx("set readonly")
	}
	if opts.Secure {
		_ = eng.RunEx("set secure")
	}
	if opts.Window != "" {
		// nvi sets "window=size" before the startup files; a bad size is
		// reported before the first screen, and the editor starts anyway.
		if n, msg := windowArg(opts.Window); msg != "" {
			eng.AddStartupMessage(msg)
		} else {
			eng.SetStartupWindow(n)
		}
	}

	if !opts.NoStartup && !batch && !opts.Silent {
		if err := eng.LoadStartup(); err != nil {
			// A startup file that cannot be read ends the editor (nvi
			// ex_exrc fails, and main exits 1). Its message, after any
			// the startup queued, goes on nvi's ex screen like the
			// other startup messages: no program name (D391).
			fe.Close()
			eng.AddStartupMessage(err.Error())
			writeStartupOutput(h, fe, stdout, eng)
			return 1
		}
		if eng.ShouldQuit() {
			// What the startup files wrote stays on the terminal, as
			// after a -c command that quits (D427).
			writeStartupOutput(h, fe, stdout, eng)
			return 0
		}
	}

	// nvi order (common/main.c): with no -c command the editor switches to
	// the vi or ex screen before the first file, so file_init's recovery
	// report is vi's. With -c, and in ex, the screen is still ex's and the
	// report is printed before it. A batch script is ex.
	if exMode || len(opts.Commands) > 0 {
		eng.ReportRecoveryAtStartup()
	}

	// nvi order (common/main.c): the -t tag is looked up before any file is
	// loaded (ex_tag_first). When it is found its file is edited first, and
	// the file arguments follow it in the argument list; when it is not, the
	// files are edited as usual and the tag error stays on the message line.
	openArgs := set.Args()
	tagLoaded := false
	var tagErr error
	if opts.Tag != "" {
		// nvi looks the tag up on the ex screen when it has not switched
		// to vi yet: ex mode, or vi with -c (common/main.c). A search
		// miss is then startup output, and the file starts on its last
		// line. vi -t with no -c has already switched to vi.
		if exMode || len(opts.Commands) > 0 {
			eng.SetTagExScreen()
		}
		tagLoaded, tagErr = eng.StartupTag(opts.Tag, openArgs)
	}
	if tagLoaded {
		// The tag's file is loaded.
	} else if opts.Recover && len(openArgs) == 0 {
		fe.Close()
		entries, err := eng.ListRecoverable()
		if err != nil {
			fmt.Fprintf(stderr, "%s: %s\n", progname, engine.MessageText(err.Error()))
			return 1
		}
		if len(entries) == 0 {
			fmt.Fprintf(stdout, "%s: No files to recover\n", progname)
			return 0
		}
		for _, ent := range entries {
			fmt.Fprintf(stdout, "%s: %s\n", ent.Mtime.Format(time.ANSIC), ent.Orig)
		}
		return 0
	} else if eng.StartupFile() {
		// A startup command (EXINIT or an exrc file: :e, :n, :tag) edited
		// a file: it is the first file, and the file arguments come after
		// it, as in nvi's main (D388).
		eng.FollowStartupFile(openArgs)
	} else if opts.Recover {
		if err := eng.Recover(openArgs[0]); err != nil {
			fe.Close()
			fmt.Fprintln(stderr, engine.MessageText(err.Error())) // nvi rcv_read's message has no prefix
			return 1
		}
	} else if len(openArgs) == 0 {
		// No file: edit a throwaway temp file like nvi -- vi.XXXXXX in the
		// directory option ($TMPDIR by default), removed on exit. :w with no
		// name writes it; quitting discards it.
		tmpPath, err := eng.MakeTempFile()
		if err != nil {
			fe.Close()
			fmt.Fprintf(stderr, "%s: %s\n", progname, engine.MessageText(err.Error()))
			return 1
		}
		defer os.Remove(tmpPath)
		if err := eng.Open(tmpPath); err != nil {
			fe.Close()
			fmt.Fprintf(stderr, "%s: %s\n", progname, engine.MessageText(err.Error()))
			return 1
		}
		eng.SetTemporary()
	} else if err := eng.OpenArgs(openArgs); err != nil {
		fe.Close()
		fmt.Fprintf(stderr, "%s: %s\n", progname, engine.MessageText(err.Error()))
		return 1
	}
	if exMode || len(opts.Commands) > 0 {
		eng.ShowOpenMessages()
	}

	// Then the -c/+cmd command runs (c_option), on the last line of the
	// file. It may quit the editor (e.g. -c wq). Its output and errors are
	// shown before the first screen (the frontend's "Press Enter to
	// continue"), or, in batch mode, on standard output.
	switch {
	case tagErr == nil:
	case !exMode && len(opts.Commands) == 0:
		// nvi has switched to vi before the tag lookup: the error
		// waits for the first screen, ahead of the status line (D430).
		eng.ShowStartupTagError(tagErr.Error())
	default:
		// The screen is still ex's: -c keeps it through the tag lookup
		// (common/main.c), and ex mode never left it. The error is
		// printed there, before the -c output, and main then waits at
		// "Press Enter to continue" (D478, D479).
		for _, m := range strings.Split(tagErr.Error(), "\n") {
			if m != "" {
				eng.AddStartupMessage(m)
			}
		}
	}
	cmdOK := true
	for _, cmd := range opts.Commands {
		if tagLoaded && !exMode {
			// After a -t jump vi runs the command as a colon
			// command once it starts (D411).
			eng.QueueStartupColon(cmd)
			continue
		}
		cmdOK = eng.RunStartupCmd(cmd, batch)
	}
	if batch {
		for _, o := range eng.TakeStartupOutput() {
			fmt.Fprintln(stdout, o)
		}
		// A -c command whose own function fails (no match, a bad :set)
		// ends the session before the script is read, as in nvi (ex_cmd's
		// SC_EXIT_FORCE, common/main.c). nvi exits 0 there, which looks
		// like an nvi bug; govi exits 1 (user, 2026-12-07). One that fails
		// in its parsing (an unknown command, a bad address) does not:
		// the whole script runs, and its exit status is the script's.
		// nvi asks "Press Enter to continue" there and reads the answer
		// from the script; govi does not ask (D320).
		if !cmdOK && eng.StartupCmdEndsBatch() {
			return 1
		}
	}
	if eng.ShouldQuit() {
		// What the quitting command printed (-c wq: "file: N lines, M
		// characters") goes on nvi's ex screen, from the terminal's last
		// row (D211, D323).
		writeStartupOutput(h, fe, stdout, eng)
		return 0
	}

	if exMode {
		eng.EnterEx()
	}
	if batch {
		return runBatch(eng, stdin, stdout, stderr, scripted)
	}

	stopIntr()
	runEditor(fe)
	if f, ok := fe.(interface{ StartError() error }); ok && f.StartError() != nil {
		fmt.Fprintln(stderr, startErrorMsg(progname, f.StartError()))
		return 1
	}
	if eng.ScriptFailed() {
		return 1
	}
	return 0
}

// writeStartupOutput writes the startup output on the terminal when the editor
// ends without a screen: below what is there already when the frontend has
// written some of it (a :! command among the startup commands).
func writeStartupOutput(h *Host, fe editorHost, stdout io.Writer, eng *engine.Engine) {
	lines := eng.TakeStartupLines()
	if tr, ok := fe.(engine.TerminalRunner); ok && len(lines) > 0 {
		tr.StartupWrite(lines)
		return
	}
	h.terminal().WriteStartupLines(stdout, eng.IntOption("lines"), lines)
}

// noTerminalMsg is nvi's message for vi mode without a terminal.
const noTerminalMsg = "ex/vi: Vi's standard input and output must be a terminal"

// startErrorMsg is the message for a screen that did not start. The screen is
// /dev/tty, whatever standard input and output are, so "grep -l x * | xargs vi"
// works, where nvi refuses. With no terminal at all the message is nvi's (D545).
func startErrorMsg(progname string, err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) && pe.Path == "/dev/tty" {
		return noTerminalMsg
	}
	return fmt.Sprintf("%s: cannot initialize terminal: %v", progname, err)
}

// catchStartupInterrupts passes a SIGINT -- the terminal is still in cooked
// mode, so ^C is a signal -- to the engine (Engine.Interrupt) until stop is
// called, instead of letting it kill the editor. stop ends that and drops an
// interrupt nothing used, so it cannot stop the first command typed. It may
// be called more than once.
func catchStartupInterrupts(eng *engine.Engine) (stop func()) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt)
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		for {
			select {
			case <-ch:
				// The terminal's ^C, which a startup command's
				// utility has had too (InterruptSignal).
				eng.InterruptSignal()
			case <-done:
				return
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			signal.Stop(ch)
			close(done)
			<-finished
			eng.ClearInterrupt()
		})
	}
}

// nullHost is the editor host for ex batch mode: there is no terminal, and
// all output flows through ExFeedLine's return values. stdin, stdout and
// stderr are the editor's own streams, handed to a :! utility (see RunBang)
// and to :sh (RunShell).
type nullHost struct {
	host   *Host
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
}

func (nullHost) Render(engine.View, engine.ChangeSet) {}
func (nullHost) Bell()                                {}
func (nullHost) SetTitle(string)                      {}
func (nullHost) Close()                               {}
func (nullHost) Attach(*engine.Engine)                {}
func (nullHost) Run()                                 {}

// RunBang runs :!cmd (no line range) for batch mode. There is no terminal, so
// the utility inherits the editor's standard input, output and error, as the
// child of nvi's ex_exec_proc (ex/ex_shell.c) does, and its output goes out as
// it is (D526). The default pty path would give the utility a terminal
// nobody types on, and a command that reads its input (e.g. a repeated filter
// via !!) would wait forever.
func (h nullHost) RunBang(shell, cmd, cwd string) error {
	c := engine.ShellCommand(shell, cmd)
	c.Dir = cwd
	c.Stdin, c.Stdout, c.Stderr = h.stdin, h.stdout, h.stderr
	return c.Run()
}

// ExWrite writes what the script line has printed so far, ahead of the output
// of a command that is about to run with the editor's standard output.
func (h nullHost) ExWrite(lines []string) {
	if h.stdout == nil {
		return
	}
	for _, l := range lines {
		fmt.Fprintln(h.stdout, l)
	}
}

// RunShell runs :sh in a batch script as nvi does: there is no batch check
// in ex_shell.c, so "<shell> -i" runs with the editor's own standard input,
// output and error (ex_exec_proc), after nvi's newline (need_newline; ex
// never sets SC_SCR_EXWROTE). The shell reads what is left of the script:
// the script is read through a buffer, as nvi's stdio reads it, so for a
// short script that is nothing, the shell exits at once and the script goes
// on; the rest of a long one is read by the shell as its commands (D369). A
// shell that exits nonzero fails the command, which stops the script (the
// engine reports it as nvi's proc_wait does).
func (h nullHost) RunShell(shell, cwd string, _ bool) error {
	if h.host != nil {
		return errNoCommands
	}
	if h.stdout != nil {
		fmt.Fprintln(h.stdout)
	}
	c := engine.ShellCommand(shell, shell+" -i")
	// Same directory :cd set. A batch script has no terminal, so :sh is this
	// path and not runShellTerminal, which already sets Dir (D447).
	if cwd != "" {
		c.Dir = cwd
	}
	c.Stdin, c.Stdout, c.Stderr = h.stdin, h.stdout, h.stderr
	return c.Run()
}

// Suspend runs :stop and :suspend in a batch script as nvi's cl_suspend does
// for ex (cl/cl_funcs.c, the SC_EX branch): the process group is sent a
// SIGTSTP, and the script goes on when it is continued. Started from a
// job-control shell the editor stops until fg; where nothing can stop it (an
// orphaned process group, no job control) the signal is dropped and the
// script goes on at once (D130, D369). Batch mode leaves the terminal modes
// as it found them, so there are none to put back around the stop.
func (h nullHost) Suspend() error {
	if h.host != nil {
		return errors.New("Suspend not supported")
	}
	batchStop()
	return nil
}

// runBatch drives ex silent mode from stdin. scripted is nvi's G_SCRIPTED
// (stdin is not a terminal): errors are reported as "script, N:" and the
// first failing command exits 1 (ex/ex.c). Without it (-s on a terminal) a
// failure is printed and the session goes on, and a quit exits 0. EOF
// without :q ends the session. A read error and an unfinished :s///c still
// exit 1 either way (ex_txt's end of file).
func runBatch(eng *engine.Engine, stdin io.Reader, stdout, stderr io.Writer, scripted bool) int {
	// Lines are read whole, however long: nvi's ex reads a script line of
	// any length (a bufio.Scanner would stop at 64 KiB). Split on newlines
	// only: a CR before the newline is part of the command, as in nvi
	// (":s/x/<CR>" breaks the line).
	rd := bufio.NewReader(stdin)
	lineno := 0
	for !eng.ShouldQuit() {
		text, rerr := rd.ReadString('\n')
		if rerr != nil && rerr != io.EOF {
			// nvi's cl_read reports a failed read as M_SYSERR "input"
			// (cl/cl_read.c) and ex stops with an error.
			fmt.Fprintf(stdout, "Error: input: %s\n", readErrText(rerr))
			return 1
		}
		if rerr == io.EOF && text == "" {
			break
		}
		text = strings.TrimSuffix(text, "\n")
		more := 0 // the further lines the command goes on in
		for eng.ExLineContinues(text) {
			next, err := rd.ReadString('\n')
			if next == "" && err == io.EOF {
				return 1 // nvi's ex_txt fails, and the command is not run
			}
			if err != nil && err != io.EOF {
				fmt.Fprintf(stdout, "Error: input: %s\n", readErrText(err))
				return 1
			}
			text += "\n" + strings.TrimSuffix(next, "\n")
			more++
		}
		if eng.ExConfirming() {
			// The answer to a :s///c question. nvi reads it with ex_txt,
			// as it reads a/i/c text; it is not a command line, so an
			// error it leads to is reported at the command's line (D383).
			cmd, _, _ := scriptLine(text, true)
			if !runScriptLine(eng, cmd, lineno, stdout, stderr, scripted) {
				return 1
			}
			confirmPrompt(eng, stdout)
			continue
		}
		for {
			lineno++
			cmd, rest, scroll := scriptLine(text, eng.ExCollecting())
			if scroll {
				// nvi writes the newline when it reads the ^D, "in case
				// the command fails" (ex/ex_txt.c).
				fmt.Fprintln(stdout)
			}
			if !runScriptLine(eng, cmd, lineno, stdout, stderr, scripted) {
				return 1
			}
			confirmPrompt(eng, stdout)
			if !scroll {
				break
			}
			// The rest of the line after the ^D is read as the next
			// command, with the next line number (D325).
			text = rest
		}
		lineno += more
	}
	if eng.ExConfirming() {
		// The script ended at a :s///c question: nvi's ex_txt fails at
		// the end of file, so the :s does, and the script with it (D383).
		out, err := eng.ExConfirmEOF()
		for _, o := range out {
			fmt.Fprintln(stdout, o)
		}
		if err != nil {
			for _, m := range batchErrors(err, lineno, scripted) {
				fmt.Fprintln(stdout, m)
			}
		}
		return 1
	}
	return 0
}

// readErrText is a failed read's reason as nvi's strerror(3) text: the
// errno's text, without Go's "read <file>: " in front, first letter capital.
func readErrText(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	s := err.Error()
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// confirmPrompt writes the prompt of a :s///c question the script line just
// run asks, if it asks one: the ^ line under the match ending in "[ynq]",
// with no newline, as nvi's ex_scprint writes it. The answer, read from the
// script, is not echoed, so what is printed next follows on the same line.
func confirmPrompt(eng *engine.Engine, stdout io.Writer) {
	if eng.ExConfirming() {
		fmt.Fprint(stdout, eng.ExPrompt())
	}
}

// scriptLine applies nvi's ex_txt (ex/ex_txt.c) to a line of the script. A
// ^D with only blanks before it in a command line ends the line: the command
// is ^D (scroll), and the rest of the line, after the ^D, is the next
// command; scroll is then true. Any other ^D is dropped: one after other
// characters of a command, and every one in a/i/c input text (a script has
// no autoindent for it to work on).
func scriptLine(text string, input bool) (cmd, rest string, scroll bool) {
	if !input {
		lead := len(text) - len(strings.TrimLeft(text, " \t"))
		if lead < len(text) && text[lead] == '\x04' {
			return "\x04", text[lead+1:], true
		}
	}
	return strings.ReplaceAll(text, "\x04", ""), "", false
}

// runScriptLine runs one command line and writes what it printed. It
// reports false when the session stops with exit 1: a script's command
// failed (nvi G_SCRIPTED), or it was :visual, which this headless host
// cannot enter. On a terminal a failure is printed and the session goes
// on (the caller then exits 0 if the command quit).
func runScriptLine(eng *engine.Engine, cmd string, lineno int, stdout, stderr io.Writer, scripted bool) bool {
	if scripted {
		eng.SetScriptLine(lineno)
	}
	out, err := eng.ExBatchLine(cmd)
	if scripted {
		lineno = eng.ScriptLine()
	}
	before, visual := eng.BatchVisual()
	if !visual {
		before = len(out)
	}
	for _, o := range out[:before] {
		fmt.Fprintln(stdout, o)
	}
	if !visual {
		if err != nil {
			for _, m := range batchErrors(err, lineno, scripted) {
				fmt.Fprintln(stdout, m)
			}
			return !scripted
		}
		return true
	}
	// :visual: nvi leaves ex at the end of the line, so what the rest of
	// the line printed went to vi's message queue; with no terminal vi
	// fails, and the queue is written to standard error, an error with
	// "ex/vi: " in front (vi/vs_msg.c, common/gs.c gs_end) (D337). This
	// host has no screen to enter, on a terminal or not.
	for _, o := range out[before:] {
		fmt.Fprintln(stderr, o)
	}
	if err != nil {
		for _, m := range batchErrors(err, lineno, scripted) {
			if !strings.HasPrefix(m, "Error: ") { // M_SYSERR has none
				m = "ex/vi: " + m
			}
			fmt.Fprintln(stderr, m)
		}
		return false
	}
	fmt.Fprintln(stderr, noTerminalMsg)
	return false
}

// batchErrors reports err. scripted is nvi's G_SCRIPTED: the lines then
// start with "script, N: ". On a terminal (-s only) they do not. A failure
// inside a :source'd file already names that file.
func batchErrors(err error, lineno int, scripted bool) []string {
	if scripted {
		return scriptErrors(err, lineno)
	}
	var se *engine.SourceError
	if errors.As(err, &se) {
		return []string{engine.MessageText(err.Error())}
	}
	var lines []string
	for _, m := range strings.Split(engine.MessageText(err.Error()), "\n") {
		if m == "" {
			continue
		}
		lines = append(lines, m)
	}
	return lines
}

// scriptErrors returns the lines that report err, a failure at the script's
// line lineno, with nvi's "script, N: " in front (common/msg.c msgq).
func scriptErrors(err error, lineno int) []string {
	// A failure inside a :source'd file is reported at that file's
	// line, not the script's (nvi msgq uses the innermost if_name).
	var se *engine.SourceError
	if errors.As(err, &se) {
		return []string{engine.MessageText(err.Error())}
	}
	var lines []string
	// One line per message (a :set reports each bad argument). A system
	// error (nvi M_SYSERR, "Error: name: reason") keeps its "Error: " in
	// front of the place (common/msg.c).
	for _, m := range strings.Split(engine.MessageText(err.Error()), "\n") {
		if m == "" {
			// A message nvi does not show in a script (an M_INFO one);
			// the script still stops (D321).
			continue
		}
		if rest, ok := strings.CutPrefix(m, "Error: "); ok {
			lines = append(lines, fmt.Sprintf("Error: script, %d: %s", lineno, rest))
			continue
		}
		lines = append(lines, fmt.Sprintf("script, %d: %s", lineno, m))
	}
	return lines
}
