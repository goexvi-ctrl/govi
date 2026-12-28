package engine

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unicode/utf8"
	"weak"

	"govi/engine/buffer"
	"govi/engine/undo"
	"govi/internal/lsp"
)

// gopls support (govi only, the gopls option): ^] in a Go file asks gopls,
// the Go language server, for the definition of the name under the cursor, in
// place of looking the name up in the tags files. The answer is a tag jump
// like any other: ^T returns from it. :gopls asks for the definition, the
// references, the callers or the implementations, which :tagnext and :tagprev
// step through. While the option is on :gc, :gd, :gi and :gr ask them too, and
// so do the vi commands gc, gd, gi and gr (goplsKeys).
//
// gopls is started by the first query and kept until the editor quits or the
// option is turned off everywhere. It is sent nothing while the user types.
// Each query first brings it up to date (goplsSync): with the text of the
// current file and of every other modified buffer, which it then uses in
// place of the files, and with what has changed on disk.

const (
	// goplsMaxChanged is the number of files changed on disk since the last
	// query above which gopls is started afresh, not told of each.
	goplsMaxChanged = 50
	// goplsBusyDelay is how long a query may take before the user is told.
	goplsBusyDelay = 400 * time.Millisecond
	goplsBusyMsg   = "Waiting for gopls..."
)

// goplsKillDelay is how long gopls is given to shut down, and then to exit,
// before it is killed.
var goplsKillDelay = time.Second

// goplsConn is a running gopls and what it has been told.
type goplsConn struct {
	root  string // the directory it was started for
	tree  bool   // root is a module or workspace: files below it count too
	cmd   *exec.Cmd
	conn  *lsp.Conn
	errs  *lastLine     // its standard error
	ended chan struct{} // closed when the process has been waited for

	open map[string]*goplsDoc // the files whose text it has from the editor
	disk map[string]goplsStat // the files below root, as of the last query
}

// goplsDoc says which text of a file gopls was last sent: the log (weak, so
// as not to keep the text of a file left since) and its generation.
type goplsDoc struct {
	log     weak.Pointer[undo.Log]
	gen     uint64
	noEOL   bool
	version int
}

type goplsStat struct {
	mtime time.Time
	size  int64
}

// lastLine is a writer that keeps the last line written to it.
type lastLine struct {
	mu  sync.Mutex
	buf []byte
}

func (l *lastLine) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buf = append(l.buf, p...)
	if i := bytes.LastIndexByte(bytes.TrimRight(l.buf, "\n"), '\n'); i >= 0 {
		l.buf = append(l.buf[:0], l.buf[i+1:]...)
	}
	if n := len(l.buf) - 1000; n > 0 {
		l.buf = append(l.buf[:0], l.buf[n:]...)
	}
	return len(p), nil
}

func (l *lastLine) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.TrimSpace(string(l.buf))
}

// goplsApplies reports whether ^] in the current file is for gopls.
func (e *Engine) goplsApplies() bool {
	s := e.scr
	return s.opts.Bool("gopls") && !s.tempFile && isGoFile(s.name)
}

func isGoFile(name string) bool { return filepath.Ext(name) == ".go" }

// goplsQueries are the questions :gopls asks, by the argument that asks them
// (any prefix will do), which also names what is being looked for.
var goplsQueries = []string{"callers", "definition", "implementations", "references"}

const goplsUsage = "[Gg]opls[!] c[allers] | d[efinition] | i[mplementations] | r[eferences]"

// exGopls implements :gopls[!] query and :Gopls (govi only): go to the first
// of the places gopls names for the word at the cursor. They are a tag group,
// as the results of :cscope find are. It does not need the gopls option,
// which is about ^].
func (e *Engine) exGopls(c *exCmd) error {
	arg := trimExBlanks(c.arg)
	for _, query := range goplsQueries {
		if arg == "" || !strings.HasPrefix(query, arg) {
			continue
		}
		return e.goplsWord(query, c.force, c.newScreen)
	}
	return errors.New("Usage: " + goplsUsage)
}

// goplsCmd is the ex command that asks query: :gr and its like (govi only).
func goplsCmd(query string) func(*Engine, *exCmd) error {
	return func(e *Engine, c *exCmd) error { return e.goplsWord(query, c.force, c.newScreen) }
}

// goplsKeys are the vi commands that begin with g (govi only, while the gopls
// option is on), by their second key, each with the ex command it runs.
var goplsKeys = map[rune]func(*Engine, *exCmd) error{
	'c': goplsCmd("callers"),
	'd': goplsCmd("definition"),
	'i': goplsCmd("implementations"),
	'n': (*Engine).exTagNext,
	'p': (*Engine).exTagPrev,
	'r': goplsCmd("references"),
}

// goplsWord asks gopls the question query about the word at the cursor and
// goes to the first place it names.
func (e *Engine) goplsWord(query string, force, newScreen bool) error {
	s := e.scr
	if s.tempFile || !isGoFile(s.name) {
		return errors.New("gopls: the current file is not a Go file")
	}
	kw, col, ok := s.curWord()
	if !ok {
		return errors.New("Cursor not in a word")
	}
	word := string(kw)
	// The group is named as :cscope find names its own ("c word").
	return e.goplsJump(query, word, col, query[:1]+" "+word, force, newScreen)
}

// goplsJump asks gopls the question query about word, which is at column col
// of the cursor's line, and goes to the first place it names. tag is the name
// of the tag group they make.
func (e *Engine) goplsJump(query, word string, col int, tag string, force, newScreen bool) error {
	if e.scr.opts.Bool("secure") {
		// gopls runs the go command.
		return errors.New("The gopls option is not supported when the secure edit option is set")
	}
	matches, err := e.goplsAsk(query, col)
	if err != nil {
		return err
	}
	if len(matches) == 0 {
		return fmt.Errorf("%s: gopls found no %s", word, query)
	}
	if err := e.tagqPush(tag, matches, force, newScreen); err != nil {
		return err
	}
	if len(matches) > 1 {
		what := query
		if query == "definition" {
			what = "definitions"
		}
		e.goplsCount(fmt.Sprintf("%s: %d %s", word, len(matches), what))
	}
	return nil
}

// goplsCount shows count, how many places were found, unless the jump had
// something of its own to say. With the status line of a file just entered it
// makes one line, which takes the status line's place (e.statusMsg): two
// messages would wait for a key. If there is no room for both, count is shown.
func (e *Engine) goplsCount(count string) {
	s := e.scr
	switch s.msg {
	case "":
		s.msg, s.msgKind = count, MsgInfo
	case e.statusMsg:
		if both := count + "; " + s.msg; utf8.RuneCountInString(both) < s.statusCols() {
			count = both
		}
		s.msg, e.statusMsg = count, count
	}
}

// The parts of the protocol's types that are used here.
type (
	lspPosition struct {
		Line      int64 `json:"line"`
		Character int   `json:"character"`
	}
	lspRange struct {
		Start lspPosition `json:"start"`
	}
	lspLocation struct {
		URI   string   `json:"uri"`
		Range lspRange `json:"range"`
	}
)

// goplsAsk asks gopls the question query about the name at column col of the
// cursor's line.
func (e *Engine) goplsAsk(query string, col int) ([]tagMatch, error) {
	s := e.scr
	path := e.canonicalPath(s.name)
	c, err := e.goplsFor(path)
	if err != nil {
		return nil, err
	}
	bufs, err := e.goplsSync(c, path)
	if err != nil {
		return nil, err
	}
	params := map[string]any{
		"textDocument": map[string]any{"uri": lsp.FileURI(path)},
		"position":     lspPosition{s.cursor.Line - 1, utf16Col(s.lineView(s.cursor.Line), col)},
	}
	var locs []lspLocation
	switch query {
	case "definition":
		err = e.goplsWait(c, c.conn.Call("textDocument/definition", params), &locs)
	case "implementations":
		err = e.goplsWait(c, c.conn.Call("textDocument/implementation", params), &locs)
	case "references":
		params["context"] = map[string]any{"includeDeclaration": false}
		err = e.goplsWait(c, c.conn.Call("textDocument/references", params), &locs)
	case "callers":
		locs, err = e.goplsCallers(c, params)
	}
	if err != nil {
		return nil, err
	}
	matches, err := e.goplsMatches(c, locs, bufs)
	if query == "callers" {
		// gopls counts every mention of the function in another as a call.
		matches = slices.DeleteFunc(matches, func(m tagMatch) bool { return !m.isCall() })
	}
	return matches, err
}

// isCall reports whether the name at m is being called: whether a "(" comes
// after it, or the "[" of type arguments.
func (m tagMatch) isCall() bool {
	line := []rune(m.search)
	rest := line[colOfUTF16(line, m.col16):]
	for len(rest) > 0 && isWordRune(rest[0]) {
		rest = rest[1:]
	}
	next := strings.TrimLeft(string(rest), " \t")
	return next != "" && (next[0] == '(' || next[0] == '[')
}

// goplsCallers returns the places in functions that mention the function at the position in params.
func (e *Engine) goplsCallers(c *goplsConn, params any) ([]lspLocation, error) {
	var items []json.RawMessage
	err := e.goplsWait(c, c.conn.Call("textDocument/prepareCallHierarchy", params), &items)
	if err != nil {
		return nil, err
	}
	var locs []lspLocation
	for _, item := range items {
		var calls []struct {
			From struct {
				URI string `json:"uri"`
			} `json:"from"`
			FromRanges []lspRange `json:"fromRanges"`
		}
		err := e.goplsWait(c, c.conn.Call("callHierarchy/incomingCalls", map[string]any{"item": item}), &calls)
		if err != nil {
			return nil, err
		}
		for _, call := range calls {
			for _, r := range call.FromRanges {
				locs = append(locs, lspLocation{call.From.URI, r})
			}
		}
	}
	return locs, nil
}

// goplsMatches turns the places gopls named into a tag group, in the order of
// their files and lines. bufs are the files whose text gopls has from the
// editor. The text of each line is kept, to find the line by if it has moved
// by the time a :tagnext goes there.
func (e *Engine) goplsMatches(c *goplsConn, locs []lspLocation, bufs map[string]*exf) ([]tagMatch, error) {
	slices.SortStableFunc(locs, func(a, b lspLocation) int {
		return cmp.Or(strings.Compare(a.URI, b.URI),
			cmp.Compare(a.Range.Start.Line, b.Range.Start.Line),
			cmp.Compare(a.Range.Start.Character, b.Range.Start.Character))
	})
	locs = slices.Compact(locs)
	var matches []tagMatch
	var uri, name string
	var lineText func(lno int64) string
	for _, l := range locs {
		if l.URI != uri || name == "" {
			file, err := lsp.FilePath(l.URI)
			if err != nil {
				return nil, err
			}
			// A file outside root -- the standard library, a dependency --
			// is one this gopls knows. A query made from it goes to the
			// same one.
			if root, _ := goplsRoot(file); e.gopls[root] == nil {
				e.gopls[root] = c
			}
			uri, name = l.URI, e.goplsName(file)
			lineText = goplsLines(file, bufs[file])
		}
		lno := l.Range.Start.Line + 1
		matches = append(matches, tagMatch{
			file:   name,
			line:   lno,
			search: lineText(lno),
			hasPos: true,
			col16:  l.Range.Start.Character,
		})
	}
	return matches, nil
}

// goplsLines returns a function for the text of the lines of a file: of the
// buffer x, or if that is nil of the file on disk. A line that is not there is
// "".
func goplsLines(file string, x *exf) func(lno int64) string {
	if x != nil {
		return func(lno int64) string {
			if lno > x.store.Lines() {
				return ""
			}
			line, _ := x.store.View(lno)
			return lineUTF8(line)
		}
	}
	data, _ := os.ReadFile(file)
	lines := bytes.Split(data, []byte("\n"))
	return func(lno int64) string {
		if lno > int64(len(lines)) {
			return ""
		}
		return string([]rune(string(lines[lno-1]))) // as lineUTF8 has it
	}
}

// goplsPlace puts the cursor on m, a place gopls named, whose file is the
// current one. If the line is not as it was then, the nearest one with its text
// is taken for it. A line whose text is not known is gone to by its number.
func (e *Engine) goplsPlace(m tagMatch, tag string, switched bool) {
	s := e.scr
	n := s.lineCount()
	is := func(lno int64) bool {
		return lno >= 1 && lno <= n && (m.search == "" || lineUTF8(s.lineView(lno)) == m.search)
	}
	lno := clampLine(s, m.line)
	for d := int64(0); d < n; d++ {
		for _, at := range []int64{lno - d, lno + d} {
			if is(at) {
				s.cursor = Pos{Line: at, Col: colOfUTF16(s.lineView(at), m.col16)}
				s.clampCursor()
				return
			}
		}
	}
	s.cursor = Pos{Line: lno, Col: s.firstNonBlank(lno)}
	s.clampCursor()
	e.tagAddrErr(switched, tag+": the line has changed since gopls was asked")
}

// goplsName returns the name to edit path under: the name it has in a screen
// that shows it, else its name from the current directory if it is below
// that, else path.
func (e *Engine) goplsName(path string) string {
	if cur := e.canonicalPath(e.scr.name); path == cur || sameFile(path, cur) {
		return e.scr.name
	}
	if x := e.findExf(e.scr, path); x != nil {
		return x.name
	}
	e.ensureCwd()
	if rel, err := filepath.Rel(e.cwd, path); err == nil && filepath.IsLocal(rel) {
		return rel
	}
	return path
}

// goplsRoot returns the directory to run gopls in for the file at path: that
// of the nearest go.work, else that of the nearest go.mod (tree is then
// true), else the file's own.
func goplsRoot(path string) (root string, tree bool) {
	names := []string{"go.work", "go.mod"}
	if os.Getenv("GOWORK") == "off" {
		names = names[1:]
	}
	for _, name := range names {
		for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
			if fi, err := os.Stat(filepath.Join(dir, name)); err == nil && fi.Mode().IsRegular() {
				return dir, true
			}
			if dir == filepath.Dir(dir) {
				break
			}
		}
	}
	return filepath.Dir(path), false
}

// goplsFor returns the gopls for the file at path, starting it if need be.
func (e *Engine) goplsFor(path string) (*goplsConn, error) {
	root, tree := goplsRoot(path)
	if c := e.gopls[root]; c != nil {
		if c.conn.Err() == nil {
			return c, nil
		}
		return c, e.goplsRestart(c) // it has died since
	}
	c := &goplsConn{root: root, tree: tree}
	if err := e.goplsStart(c); err != nil {
		return nil, err
	}
	if e.gopls == nil {
		e.gopls = map[string]*goplsConn{}
	}
	e.gopls[root] = c
	return c, nil
}

func (e *Engine) goplsRestart(c *goplsConn) error {
	c.stop()
	err := e.goplsStart(c)
	if err != nil {
		e.goplsDrop(c)
	}
	return err
}

// goplsDrop forgets c, which has been stopped.
func (e *Engine) goplsDrop(c *goplsConn) {
	for root, x := range e.gopls {
		if x == c {
			delete(e.gopls, root)
		}
	}
}

// goplsStop stops every gopls: at exit, and when the option is off in every
// screen, for the memory it takes.
func (e *Engine) goplsStop() {
	for _, c := range e.gopls {
		if c.cmd != nil {
			c.stop()
			c.cmd = nil // it may be here under another root too
		}
	}
	e.gopls = nil
}

// goplsOptSet follows a change of the gopls option.
func (e *Engine) goplsOptSet() {
	for _, list := range [][]*screen{e.screens, e.bg} {
		for _, s := range list {
			if s.opts.Bool("gopls") {
				return
			}
		}
	}
	e.goplsStop()
}

// goplsCommand finds the gopls to run. A test may replace it.
var goplsCommand = findGopls

// findGopls finds gopls in PATH, or where "go install" puts it, which is often
// not in the PATH of an editor started from the desktop.
func findGopls() (string, error) {
	if path, err := exec.LookPath("gopls"); err == nil {
		return path, nil
	}
	dirs := []string{os.Getenv("GOBIN")}
	for _, dir := range filepath.SplitList(os.Getenv("GOPATH")) {
		dirs = append(dirs, filepath.Join(dir, "bin"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, "go", "bin"))
	}
	for _, dir := range dirs {
		if filepath.IsAbs(dir) {
			if path, err := exec.LookPath(filepath.Join(dir, "gopls")); err == nil {
				return path, nil
			}
		}
	}
	return "", errors.New("gopls: not found; install it with: go install golang.org/x/tools/gopls@latest")
}

// goDirs are the directories Go's installers put the go command in.
var goDirs = []string{"/usr/local/go/bin", "/opt/homebrew/bin", "/usr/local/bin"}

// goplsEnv returns the environment for gopls. It needs the go command, and
// without one says only "no views". The PATH of an editor started from the
// desktop may not have it, so the usual directories are added if one does.
func goplsEnv() ([]string, error) {
	env := os.Environ()
	if _, err := exec.LookPath("go"); err == nil {
		return env, nil
	}
	dirs := goDirs
	if root := os.Getenv("GOROOT"); filepath.IsAbs(root) {
		dirs = append([]string{filepath.Join(root, "bin")}, dirs...)
	}
	for _, dir := range dirs {
		if _, err := exec.LookPath(filepath.Join(dir, "go")); err == nil {
			return append(env, "PATH="+os.Getenv("PATH")+string(filepath.ListSeparator)+dir), nil
		}
	}
	return nil, errors.New("gopls: the go command, which it needs, was not found")
}

// goplsStart starts gopls for c.root.
func (e *Engine) goplsStart(c *goplsConn) error {
	path, err := goplsCommand()
	if err != nil {
		return err
	}
	env, err := goplsEnv()
	if err != nil {
		return err
	}
	// Look at the files first: what changes from here on is news to gopls.
	if c.disk, err = e.goplsScan(c); err != nil {
		return err
	}
	c.open = map[string]*goplsDoc{}
	c.errs = &lastLine{}
	cmd := exec.Command(path)
	cmd.Dir = c.root
	cmd.Env = env
	cmd.Stderr = c.errs
	cmd.WaitDelay = goplsKillDelay
	// The terminal's ^C and ^Z are for the editor alone.
	newGroup(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("gopls: %v", err)
	}
	c.cmd = cmd
	c.conn = lsp.NewConn(out, in)
	c.ended = make(chan struct{})
	go func(conn *lsp.Conn, ended chan struct{}) {
		<-conn.Done() // all its output has been read
		_ = cmd.Wait()
		close(ended)
	}(c.conn, c.ended)

	uri := lsp.FileURI(c.root)
	err = e.goplsWait(c, c.conn.Call("initialize", map[string]any{
		"processId":        os.Getpid(),
		"rootUri":          uri,
		"workspaceFolders": []any{map[string]any{"uri": uri, "name": filepath.Base(c.root)}},
		"capabilities": map[string]any{
			"workspace": map[string]any{"configuration": true},
		},
	}), nil)
	if err != nil {
		c.stop()
		return err
	}
	return c.conn.Notify("initialized", map[string]any{})
}

// stop ends the process: politely, and if that takes too long by killing it.
func (c *goplsConn) stop() {
	if c.conn.Err() == nil {
		call := c.conn.Call("shutdown", nil)
		select {
		case <-call.Done():
		case <-time.After(goplsKillDelay):
		}
		_ = c.conn.Notify("exit", nil)
	}
	c.conn.Close()
	select {
	case <-c.ended:
	case <-time.After(goplsKillDelay):
		interruptCmd(c.cmd, true)()
		<-c.ended
	}
}

// goplsWait waits for the reply to call and stores its result in v (nil for
// none). A ^C ends the wait. gopls itself goes on: what it has loaded by then
// is of use to the next query.
func (e *Engine) goplsWait(c *goplsConn, call *lsp.Call, v any) error {
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	busy := time.NewTimer(goplsBusyDelay)
	defer busy.Stop()
	for {
		select {
		case <-call.Done():
			if v == nil {
				v = new(any)
			}
			err := call.Result(v)
			switch {
			case err == nil:
				return nil
			case c.conn.Err() == nil: // an error reply
				msg, _, _ := strings.Cut(err.Error(), "\n")
				return fmt.Errorf("gopls: %s", msg)
			}
			// Its last words come through another pipe.
			select {
			case <-c.ended:
			case <-time.After(goplsKillDelay):
			}
			if msg := c.errs.String(); msg != "" {
				return fmt.Errorf("gopls ended: %s", msg)
			}
			return fmt.Errorf("gopls ended: %v", err)
		case <-e.interruptCh:
			call.Cancel()
			return errInterrupted
		case <-tick.C:
			// For a host that has to be asked for its input, and for a
			// fatal signal.
			if e.stopWaiting() {
				call.Cancel()
				return errInterrupted
			}
		case <-busy.C:
			e.showBusy(goplsBusyMsg)
			defer e.showBusy("")
		}
	}
}

// goplsSync brings gopls up to date, and returns the buffers whose text it has
// in place of their files, by path. It is told of the buffers that differ from
// their files, of the current file (path), which it must have open to answer
// for a file of another operating system, and of the files changed on disk
// since the last query.
func (e *Engine) goplsSync(c *goplsConn, path string) (map[string]*exf, error) {
	disk, err := e.goplsScan(c)
	if err != nil {
		return nil, err
	}
	var changed []string
	afresh := false
	note := func(file string) {
		changed = append(changed, file)
		afresh = afresh || !isGoFile(file)
	}
	for file, st := range disk {
		if old, ok := c.disk[file]; !ok || old != st {
			note(file)
		}
	}
	for file := range c.disk {
		if _, ok := disk[file]; !ok {
			note(file)
		}
	}
	if afresh || len(changed) > goplsMaxChanged {
		// The module itself has changed, or a great deal has (another
		// branch was checked out).
		if err := e.goplsRestart(c); err != nil {
			return nil, err
		}
		changed = nil
	} else {
		c.disk = disk
	}

	want := map[string]*exf{path: e.scr.exf}
	for _, list := range [][]*screen{e.screens, e.bg} {
		for _, s := range list {
			if s.modified && !s.tempFile && isGoFile(s.name) {
				file := e.canonicalPath(s.name)
				if want[file] == nil && c.covers(file) {
					want[file] = s.exf
				}
			}
		}
	}
	for file := range c.open {
		if want[file] == nil {
			c.closeDoc(file)
		}
	}
	for _, file := range changed {
		// gopls is slow to act on the message made for this
		// (workspace/didChangeWatchedFiles), about half a second: a query
		// sent right after it gets an answer from the old files. A file
		// that is opened and closed again is read at once.
		if want[file] == nil {
			text, _ := os.ReadFile(file) // none if it was removed
			c.openDoc(file, strings.ToValidUTF8(string(text), "\uFFFD"), 1)
			c.closeDoc(file)
		}
	}
	for file, x := range want {
		log := weak.Make(x.log)
		doc := c.open[file]
		if doc != nil && doc.log == log && doc.gen == x.log.Gen() && doc.noEOL == x.log.NoEOL {
			continue
		}
		text, err := goplsText(x)
		if err != nil {
			return nil, err
		}
		version := 1
		if doc == nil {
			c.openDoc(file, text, version)
		} else {
			version = doc.version + 1
			_ = c.conn.Notify("textDocument/didChange", map[string]any{
				"textDocument":   map[string]any{"uri": lsp.FileURI(file), "version": version},
				"contentChanges": []any{map[string]any{"text": text}},
			})
		}
		c.open[file] = &goplsDoc{log: log, gen: x.log.Gen(), noEOL: x.log.NoEOL, version: version}
	}
	return want, nil
}

func (c *goplsConn) openDoc(file, text string, version int) {
	_ = c.conn.Notify("textDocument/didOpen", map[string]any{
		"textDocument": map[string]any{
			"uri": lsp.FileURI(file), "languageId": "go", "version": version, "text": text,
		},
	})
}

func (c *goplsConn) closeDoc(file string) {
	delete(c.open, file)
	_ = c.conn.Notify("textDocument/didClose", map[string]any{
		"textDocument": map[string]any{"uri": lsp.FileURI(file)},
	})
}

// covers reports whether file is one of those gopls was started for.
func (c *goplsConn) covers(file string) bool {
	if !c.tree {
		return filepath.Dir(file) == c.root
	}
	rel, err := filepath.Rel(c.root, file)
	return err == nil && filepath.IsLocal(rel)
}

// goplsScan looks up the Go files and module files c was started for.
func (e *Engine) goplsScan(c *goplsConn) (map[string]goplsStat, error) {
	disk := map[string]goplsStat{}
	err := filepath.WalkDir(c.root, func(path string, d fs.DirEntry, err error) error {
		if e.Interrupted() {
			return errInterrupted
		}
		if err != nil {
			return nil // unreadable, or gone since: as if it were not there
		}
		name := d.Name()
		if d.IsDir() {
			// The directories the go command passes over.
			if path != c.root && (!c.tree || name[0] == '.' || name[0] == '_' ||
				name == "testdata" || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		switch {
		case isGoFile(name), name == "go.mod", name == "go.work", name == "go.sum":
			if fi, err := os.Stat(path); err == nil && fi.Mode().IsRegular() {
				disk[path] = goplsStat{fi.ModTime(), fi.Size()}
			}
		}
		return nil
	})
	return disk, err
}

// goplsText returns the text of x as UTF-8. A byte that is not UTF-8 is
// U+FFFD, which is also how gopls reads one from a file.
func goplsText(x *exf) (string, error) {
	var b strings.Builder
	n := x.store.Lines()
	for lno := int64(1); lno <= n; lno++ {
		line, err := x.store.View(lno)
		if err != nil {
			return "", err
		}
		writeUTF8(&b, line)
		if lno < n || !x.log.NoEOL {
			b.WriteByte('\n')
		}
	}
	return b.String(), nil
}

func writeUTF8(b *strings.Builder, line []rune) {
	for _, r := range line {
		if _, raw := buffer.RawByte(r); raw {
			r = utf8.RuneError
		}
		b.WriteRune(r)
	}
}

// lineUTF8 returns line as goplsText has it.
func lineUTF8(line []rune) string {
	var b strings.Builder
	writeUTF8(&b, line)
	return b.String()
}

// utf16Len is the length of r in UTF-16, the unit of the protocol's columns.
func utf16Len(r rune) int {
	if _, raw := buffer.RawByte(r); raw {
		return 1 // sent as U+FFFD
	}
	return max(utf16.RuneLen(r), 1)
}

// utf16Col returns the UTF-16 column of column col of line.
func utf16Col(line []rune, col int) int {
	n := 0
	for _, r := range line[:min(col, len(line))] {
		n += utf16Len(r)
	}
	return n
}

// colOfUTF16 returns the column of line that has UTF-16 column col16.
func colOfUTF16(line []rune, col16 int) int {
	for i, r := range line {
		if col16 <= 0 {
			return i
		}
		col16 -= utf16Len(r)
	}
	return len(line)
}
