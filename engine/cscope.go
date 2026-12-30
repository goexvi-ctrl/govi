package engine

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// cscope support: :cscope (alias :cs) drives one or more cscope subprocesses,
// each kept running in line-oriented mode ("cscope -dl -f cscope.out"), and
// turns "cscope find" queries into tag jumps that integrate with the tag stack
// (^T) and :tagnext/:tagprev navigation. This mirrors nvi's ex/ex_cscope.c.
//
// A connection talks to its subprocess over two pipes: we write "<n><pattern>\n"
// (n is the query number) and read back, in fgets chunks of 2047 bytes, any
// lines before "cscope: <count> lines\n" (shown as "<dir>: \"...\""), that many
// result lines, and a ">> " prompt. Each result line is
//
//	<filename> <context> <line number> <pattern>

const (
	cscopeDBFile = "cscope.out"   // default database name (nvi CSCOPE_DBFILE)
	cscopePaths  = "cscope.tpath" // optional file of result search paths
	cscopePrompt = ">> "          // cscope line-mode prompt (nvi CSCOPE_PROMPT)
)

// cscopeQueries maps a "find" type letter to its cscope query number by index:
// the position of the letter in this string is the number sent to cscope (nvi
// CSCOPE_QUERIES, where index 5 -- a space -- is the unused "change" query).
const cscopeQueries = "sgdct efi"

// findHelp is the usage text for "cscope find" (nvi FINDHELP).
const findHelp = `find c|d|e|f|g|i|s|t buffer|pattern
      c: find callers of name
      d: find all function calls made from name
      e: find pattern
      f: find files with name as substring
      g: find definition of name
      i: find files #including name
      s: find all uses of name
      t: find assignments to name`

// cscopeConn is one running cscope subprocess connection (nvi CSC).
type cscopeConn struct {
	// dir is the directory the database lives in, named as nvi names it
	// (csc->dname): the directory argument as given, the part of a database
	// path before its last '/', or "." for a bare database file name. It is
	// what ":display connections" prints and the prefix of result file names.
	dir   string
	paths []string // directories to search for result file names
	// mtime is the database's modification time in whole seconds; files
	// older than it use the line number. Like nvi (csc->mtime = st_mtime)
	// it drops the sub-second part, so a file changed in the same second
	// as the database does not count as older.
	mtime int64
	// resolve maps a name relative to the editor's current directory to one
	// the filesystem can use (Engine.resolvePath). Like nvi, which stats the
	// names with the process directory, it is applied at each use, so the
	// names keep their nvi form after a :cd.
	resolve func(string) string
	cmd     *exec.Cmd
	in      io.WriteCloser // cscope's stdin (we write queries here)
	// stdout is the read end of the pipe cscope's stdout and stderr share.
	// terminate closes it before Wait: a child still writing otherwise
	// blocks on the full pipe and Wait never returns.
	stdout io.ReadCloser
	out    *bufio.Reader // buffered read of stdout
}

// cscopeKillDelay is how long terminate waits for the child to exit after
// its pipes are closed. Closing the pipes is what makes a cscope that is
// still writing die (EPIPE), as nvi's terminate does by closing from_fp
// first; a child that stays up anyway is killed so :cs kill, :cs reset
// and quitting cannot hang.
var cscopeKillDelay = time.Second

// cscopeCmd is one "cscope" subcommand (nvi CC).
type cscopeCmd struct {
	name  string
	fn    func(e *Engine, arg string, force bool) error
	help  string
	usage string
}

func cscopeCmds() []cscopeCmd {
	return []cscopeCmd{
		{"add", (*Engine).cscopeAdd, "Add a new cscope database", "add file | directory"},
		{"find", func(e *Engine, arg string, force bool) error { return e.cscopeFind(arg, force) },
			"Query the databases for a pattern", findHelp},
		{"help", func(e *Engine, arg string, _ bool) error { return e.cscopeHelp(arg) },
			"Show help for cscope commands", "help [command]"},
		{"kill", func(e *Engine, arg string, _ bool) error { return e.cscopeKill(arg) },
			"Kill a cscope connection", "kill number"},
		{"reset", func(e *Engine, _ string, _ bool) error { e.cscopeReset(); return nil },
			"Discard all current cscope connections", "reset"},
	}
}

// lookupCscopeCmd returns the subcommand matched by name (a unique prefix, nvi
// lookup_ccmd: first table entry the name is a prefix of).
func lookupCscopeCmd(name string) *cscopeCmd {
	cmds := cscopeCmds()
	for i := range cmds {
		if strings.HasPrefix(cmds[i].name, name) {
			return &cmds[i]
		}
	}
	return nil
}

// exCscope implements :cscope (:cs) command [args] -- dispatch to a subcommand.
func (e *Engine) exCscope(c *exCmd) error {
	// Pick up CSCOPE_DIRS once, like nvi's start_cscopes.
	if !e.cscopeInit {
		e.cscopeInit = true
		e.startCscopesFromEnv(c.force)
	}

	// The subcommand word is split on C isspace (ex/ex_cscope.c), not
	// on blanks alone: a form feed or vertical tab ends the word.
	sub, rest := splitFirstWord(c.arg)
	if sub == "" {
		return fmt.Errorf(`Use "cscope help" for help`)
	}
	ccp := lookupCscopeCmd(sub)
	if ccp == nil {
		return fmt.Errorf(`Use "cscope help" for help`)
	}
	return ccp.fn(e, rest, c.force)
}

// startCscopesFromEnv adds a connection for each directory in CSCOPE_DIRS (nvi
// EXTENSION #1), a tab/space/colon separated list, when the variable is set.
func (e *Engine) startCscopesFromEnv(force bool) {
	dirs := os.Getenv("CSCOPE_DIRS")
	if dirs == "" {
		return
	}
	for _, d := range strings.FieldsFunc(dirs, func(r rune) bool {
		return r == '\t' || r == ' ' || r == ':'
	}) {
		// Best effort, like nvi: a bad directory in the list is skipped.
		_ = e.cscopeAdd(d, force)
	}
}

// splitFirstWord splits s into its first isspace-delimited word and the
// remainder (leading isspace of the remainder skipped). The separator is
// C isspace on ASCII (ex/ex_cscope.c), so form feed and vertical tab end
// the subcommand. A Unicode space does not: it stays inside the word.
func splitFirstWord(s string) (word, rest string) {
	i := 0
	for i < len(s) && isExSpace(rune(s[i])) {
		i++
	}
	s = s[i:]
	j := 0
	for j < len(s) && !isExSpace(rune(s[j])) {
		j++
	}
	if j >= len(s) {
		return s, ""
	}
	k := j
	for k < len(s) && isExSpace(rune(s[k])) {
		k++
	}
	return s[:j], s[k:]
}

// cscopeAdd implements "cscope add file|dir": start a cscope process on the
// database in the given directory (or the given database file).
func (e *Engine) cscopeAdd(arg string, force bool) error {
	dname := trimExBlanks(arg)
	if dname == "" {
		return e.cscopeHelp("add")
	}
	// Expand %/#/glob like nvi's argv_exp2; "add" takes exactly one name.
	names, err := e.expandFileArgs(dname)
	if err != nil {
		return err
	}
	if len(names) > 1 {
		return fmt.Errorf("%s: expanded into too many file names", dname)
	}
	if len(names) == 1 {
		dname = names[0]
	}

	// The argument may be a database file or a directory containing one. Split
	// it into the directory that holds the database and the database file name
	// the way nvi's cscope_add does, keeping the directory as typed: a
	// directory argument is the directory, "a/b/db" is "a/b" and "db", and a
	// bare "db" is "." and "db". Result file names are built on that name
	// (see resolveFile), so they come out as nvi's "./m.c" or "sub/m.c", not
	// absolute paths. A failed stat is nvi's M_SYSERR on the name as typed, or
	// on "name/cscope.out" for a directory.
	info, err := os.Stat(e.resolvePath(dname))
	if err != nil {
		return fileSysErr(dname, err)
	}
	var dir, dbname string
	if info.IsDir() {
		dir = dname
		dbname = cscopeDBFile
		info, err = os.Stat(e.resolvePath(dname + "/" + cscopeDBFile))
		if err != nil {
			return fileSysErr(dname+"/"+cscopeDBFile, err)
		}
	} else if i := strings.LastIndexByte(dname, '/'); i >= 0 {
		dir, dbname = dname[:i], dname[i+1:]
	} else {
		dir, dbname = ".", dname
	}

	conn := &cscopeConn{dir: dir, mtime: info.ModTime().Unix(), resolve: e.resolvePath}
	conn.paths = conn.getPaths()
	if err := conn.start(dbname); err != nil {
		return err
	}
	if err := conn.readPrompt(); err != nil {
		conn.terminate()
		return fmt.Errorf("%s: %v", dir, err)
	}
	// The newest connection comes first (nvi LIST_INSERT_HEAD): it is number
	// 1 in :display and for :cs kill, and :cs find asks it first (D468).
	e.cscopes = append([]*cscopeConn{conn}, e.cscopes...)
	return nil
}

// getPaths returns the directories to search for files named in cscope
// results (nvi get_paths): the colon-separated entries of a cscope.tpath file in
// the database directory if present, otherwise the database directory itself.
// The entries are used as written, relative to the current directory and not
// to the database directory, as in nvi.
func (c *cscopeConn) getPaths() []string {
	data, err := os.ReadFile(c.fsPath(c.dir + "/" + cscopePaths))
	if err == nil {
		var paths []string
		for _, p := range strings.Split(string(data), ":") {
			if p = strings.TrimSpace(p); p != "" {
				paths = append(paths, p)
			}
		}
		if len(paths) > 0 {
			return paths
		}
	}
	return []string{c.dir}
}

// fsPath is name made usable by the filesystem: resolved against the editor's
// current directory. An empty name is the root, as for a database added as
// "/cscope.out", whose directory nvi names "".
func (c *cscopeConn) fsPath(name string) string {
	if name == "" {
		return "/"
	}
	if c.resolve == nil {
		return name
	}
	return c.resolve(name)
}

// start forks the cscope subprocess in line-oriented mode (nvi run_cscope):
// "cd <dir> && exec cscope -dl -f <dbname>".
func (c *cscopeConn) start(dbname string) error {
	cmd := exec.Command("cscope", "-dl", "-f", dbname)
	cmd.Dir = c.fsPath(c.dir)
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout // nvi dups stderr to the same pipe
	if err := cmd.Start(); err != nil {
		return err
	}
	c.cmd = cmd
	c.in = in
	c.stdout = out
	c.out = bufio.NewReader(out)
	return nil
}

// readPrompt reads and discards output up to and including the next ">> " prompt
// (nvi read_prompt).
func (c *cscopeConn) readPrompt() error {
	for {
		b, err := c.out.ReadByte()
		if err != nil {
			return err
		}
		if b != cscopePrompt[0] {
			continue
		}
		if b2, err := c.out.ReadByte(); err != nil {
			return err
		} else if b2 != cscopePrompt[1] {
			continue
		}
		if b3, err := c.out.ReadByte(); err != nil {
			return err
		} else if b3 != cscopePrompt[2] {
			continue
		}
		return nil
	}
}

// atPrompt reports whether the next three bytes are the ">> " prompt, without
// consuming them. It blocks until at least three bytes are available, which is
// safe at a response boundary: cscope always emits a full response (count line
// and results, or an error line) terminated by the prompt.
func (c *cscopeConn) atPrompt() bool {
	b, err := c.out.Peek(len(cscopePrompt))
	return err == nil && string(b) == cscopePrompt
}

// consumePrompt discards a ">> " prompt the caller has already confirmed with
// atPrompt.
func (c *cscopeConn) consumePrompt() error {
	_, err := c.out.Discard(len(cscopePrompt))
	return err
}

// terminate detaches from the cscope subprocess (nvi terminate, ex/ex_cscope.c).
// nvi fclose's the read pipe (from_fp) before the write pipe (to_fp), then
// waitpid. The read pipe has to go first: the child is often blocked in a
// write, and closing only its stdin leaves that write filling the pipe,
// so Wait never returns. A child that still does not exit (it ignores
// EPIPE, or is not writing) is killed after cscopeKillDelay.
func (c *cscopeConn) terminate() {
	if c.stdout != nil {
		_ = c.stdout.Close()
		c.stdout = nil
	}
	if c.in != nil {
		_ = c.in.Close()
		c.in = nil
	}
	cmd := c.cmd
	c.cmd = nil
	if cmd == nil || cmd.Process == nil || cmd.ProcessState != nil {
		return
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	timer := time.NewTimer(cscopeKillDelay)
	select {
	case <-done:
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
	case <-timer.C:
		_ = cmd.Process.Kill()
		<-done
	}
}

// cscopeReset terminates and discards every cscope connection (nvi cscope_reset).
func (e *Engine) cscopeReset() {
	e.cscopeCont = nil
	for _, c := range e.cscopes {
		c.terminate()
	}
	e.cscopes = nil
}

// dropCscope terminates c and removes it from the connection list. nvi's
// parse io_err calls terminate, which takes the connection off the list, so
// a later "cscope kill" does not see it (D468).
func (e *Engine) dropCscope(c *cscopeConn) {
	c.terminate()
	for i, x := range e.cscopes {
		if x == c {
			e.cscopes = append(e.cscopes[:i], e.cscopes[i+1:]...)
			return
		}
	}
}

// cscopeKill implements "cscope kill number": terminate the n'th connection
// (1-based, nvi cscope_kill).
func (e *Engine) cscopeKill(arg string) error {
	// atoi skips leading isspace and stops at the first non-digit, so a
	// trailing Unicode space still selects the session. A leading
	// U+00A0 does not: it is not C isspace on a rune, and atoi of that
	// byte string is 0. Trailing non-space junk ("1foo") stays an
	// error here; nvi's atoi accepts it.
	shown := trimExSpaceLeft(arg)
	n, err := strconv.Atoi(trimExSpaceRight(shown))
	if err != nil || n < 1 || n > len(e.cscopes) {
		return fmt.Errorf("%s: no such cscope session", shown)
	}
	c := e.cscopes[n-1]
	c.terminate()
	e.cscopes = append(e.cscopes[:n-1], e.cscopes[n:]...)
	return nil
}

// cscopeHelp implements "cscope help [command]" (nvi csc_help).
func (e *Engine) cscopeHelp(arg string) error {
	arg = trimExBlanks(arg)
	if arg != "" {
		ccp := lookupCscopeCmd(arg)
		if ccp == nil {
			e.showOutput([]string{arg + " doesn't match any cscope command"})
			return nil
		}
		e.showOutput([]string{
			fmt.Sprintf("Command: %s (%s)", ccp.name, ccp.help),
			fmt.Sprintf("  Usage: %s", ccp.usage),
		})
		return nil
	}
	lines := []string{"cscope commands:"}
	for _, ccp := range cscopeCmds() {
		lines = append(lines, fmt.Sprintf("  %5s: %s", ccp.name, ccp.help))
	}
	e.showOutput(lines)
	return nil
}

// cscopeDisplay lists the running connections (nvi cscope_display), backing
// ":display connections".
func (e *Engine) cscopeDisplay() error {
	if len(e.cscopes) == 0 {
		e.showOutput([]string{"No cscope connections."})
		return nil
	}
	var lines []string
	for i, c := range e.cscopes {
		pid := 0
		if c.cmd != nil && c.cmd.Process != nil {
			pid = c.cmd.Process.Pid
		}
		lines = append(lines, fmt.Sprintf("%2d %s (process %d)", i+1, c.dir, pid))
	}
	e.showOutput(lines)
	return nil
}
