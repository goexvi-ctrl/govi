package engine

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"

	"govi/engine/regex"
)

// compileCscopePattern compiles a cscope-converted pattern. cscope searches are
// always magic and case-sensitive, independent of the editor's options, and
// need \| alternation for the blank-run expression (nvi passes SEARCH_CSCOPE,
// which forces extended REs and ignores ignorecase/magic).
func compileCscopePattern(p string) (*regex.Regex, error) {
	return regex.Compile(p, regex.Options{Magic: true, Alt: true})
}

// cscopeFind implements "cscope find <type> <pattern>": query every connection,
// collect the matches into the tag-match queue, and jump to the first one (nvi
// cscope_find). force (a trailing '!') lets the file switch happen even with
// unsaved changes.
func (e *Engine) cscopeFind(arg string, force bool) error {
	if len(e.cscopes) == 0 {
		return fmt.Errorf("No cscope connections running")
	}

	num, pattern, err := parseCscopeQuery(arg)
	if err == errCscopeFindUsage {
		// nvi's create_cs_cmd shows the "find" help (csc_help) on a usage error,
		// not an error message.
		return e.cscopeHelp("find")
	}
	if err != nil {
		return err
	}

	cont := &cscopeCont{
		conns:   append([]*cscopeConn(nil), e.cscopes...),
		num:     num,
		pattern: pattern,
		force:   force,
	}
	e.cscopeCont = cont
	err = e.cscopeDrain(cont)
	if errors.Is(err, errCscopePage) {
		// The screen is full of preamble lines. runColon shows them and
		// waits; the next key reads another screenful (D469).
		cont.page = true
		return nil
	}
	e.cscopeCont = nil
	return err
}

// errCscopeFindUsage signals that "cscope find" was given no/!malformed type or
// no pattern; nvi responds by printing the find help (csc_help), not an error.
var errCscopeFindUsage = errors.New("cscope find usage")

// parseCscopeQuery parses "<type> <pattern>" into the cscope query number and
// the search pattern (nvi create_cs_cmd). The type letter must be one of
// cscopeQueries and be followed by a blank.
func parseCscopeQuery(arg string) (num int, pattern string, err error) {
	r := []rune(arg)
	// Skip leading blanks; need a type char followed by a blank.
	i := 0
	for i < len(r) && (r[i] == ' ' || r[i] == '\t') {
		i++
	}
	if i >= len(r) || i+1 >= len(r) || !(r[i+1] == ' ' || r[i+1] == '\t') {
		return 0, "", errCscopeFindUsage
	}
	typ := r[i]
	idx := strings.IndexRune(cscopeQueries, typ)
	if idx < 0 || typ == ' ' {
		return 0, "", fmt.Errorf("%c: unknown search type: use one of %s", typ, cscopeQueries)
	}
	// Skip blanks to the pattern.
	j := i + 1
	for j < len(r) && (r[j] == ' ' || r[j] == '\t') {
		j++
	}
	if j >= len(r) {
		return 0, "", errCscopeFindUsage
	}
	return idx, string(r[j:]), nil
}

// errCscopePage stops a find whose preamble has filled the vi screen, so the
// command can wait for a key and then read on (D469).
var errCscopePage = errors.New("cscope page")

// errCscopePrompt is the ">> " prompt seen before a count line. Some cscope
// builds report a failed search as "Unable to search database" and then the
// prompt, with no count. The prompt has no newline, so fgets would block;
// it means there are no matches.
var errCscopePrompt = errors.New("cscope prompt")

// cscopeCont is one :cscope find paused between fgets calls (D469).
type cscopeCont struct {
	conns   []*cscopeConn
	num     int
	pattern string
	force   bool
	matches []tagMatch
	asked   bool   // the query was written to conns[0]
	noted   bool   // a preamble line was shown
	page    bool   // this find already paused once, so further reads page too
	after   string // the rest of the colon line, after '|'
}

// cscopeDrain reads queries for cont until the matches are in, the command
// fails, or the vi screen is full of preamble lines.
func (e *Engine) cscopeDrain(cont *cscopeCont) error {
	for len(cont.conns) > 0 {
		c := cont.conns[0]
		if !cont.asked {
			if _, err := fmt.Fprintf(c.in, "%d%s\n", cont.num, cont.pattern); err != nil {
				return err
			}
			cont.asked = true
		}
		ms, err := e.readCscope(c, cont)
		if errors.Is(err, errCscopePage) {
			return err
		}
		if err != nil {
			// parse failed: the tag queue is freed and later connections
			// are not queried (nvi cscope_find).
			return err
		}
		cont.matches = append(cont.matches, ms...)
		cont.conns = cont.conns[1:]
		cont.asked = false
	}
	if cont.noted {
		e.queueMsg()
	}
	if len(cont.matches) == 0 {
		e.infoMsg("No matches for query")
		return nil
	}
	// The group's tag is the query as nvi's create_cs_cmd stores it in
	// tqp->tag, the type letter, a space and the pattern ("g bar"), which
	// :display tags shows.
	query := cscopeQueries[cont.num:cont.num+1] + " " + cont.pattern
	return e.tagqPush(query, cont.matches, cont.force, false)
}

// readCscope reads one connection's answer (nvi parse): preamble lines, the
// count, that many result lines, and the prompt.
func (e *Engine) readCscope(c *cscopeConn, cont *cscopeCont) ([]tagMatch, error) {
	nlines, err := e.readCscopePreamble(c, cont)
	if errors.Is(err, errCscopePrompt) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var matches []tagMatch
	for ; nlines > 0; nlines-- {
		if e.Interrupted() {
			return nil, e.cscopeIOErr(c, cont, syscall.EINTR)
		}
		chunk, err := c.readFgets()
		if err != nil {
			return nil, e.cscopeIOErr(c, cont, err)
		}
		// A result line that does not fit in the fgets buffer is discarded
		// through its newline (nvi parse). It is not a preamble message.
		if !strings.Contains(chunk, "\n") {
			if err := c.discardThroughNewline(); err != nil {
				return nil, e.cscopeIOErr(c, cont, err)
			}
			continue
		}
		name, lno, search, ok := parseCscopeResult(chunk)
		if !ok {
			continue
		}
		fname, isOlder := c.resolveFile(name)
		// If the file is newer than the database, or there's no usable search
		// string, jump by line number instead of searching (nvi parse).
		if isOlder || search == "<unknown>" {
			search = ""
		}
		matches = append(matches, tagMatch{
			file:   fname,
			line:   lno,
			search: search,
			cscope: true,
		})
	}
	if err := c.readPrompt(); err != nil {
		// nvi read_prompt: any getc failure (the ">> " never arrives)
		// calls terminate and returns 1 with no message (ex/ex_cscope.c).
		// parse then fails, so later connections are not queried. This is
		// not parse's io_err, which reports "Input/output error" (D468).
		e.dropCscope(c)
		if cont != nil {
			cont.conns = removeConn(cont.conns, c)
			cont.asked = false
		}
		return nil, errQuiet
	}
	return matches, nil
}

// readCscopePreamble reads until "cscope: N lines" (nvi parse's first loop).
// Each other fgets chunk is shown as `<dir>: "<text>"`.
func (e *Engine) readCscopePreamble(c *cscopeConn, cont *cscopeCont) (int, error) {
	for {
		if e.cscopePages(cont) && e.cscopeScreenFull() {
			return 0, errCscopePage
		}
		if e.Interrupted() {
			return 0, e.cscopeIOErr(c, cont, syscall.EINTR)
		}
		if c.atPrompt() {
			if err := c.consumePrompt(); err != nil {
				return 0, fmt.Errorf("%s: %v", c.dir, err)
			}
			return 0, errCscopePrompt
		}
		chunk, err := c.readFgets()
		if err != nil {
			return 0, e.cscopeIOErr(c, cont, err)
		}
		if n, ok := parseCscopeCount(chunk); ok {
			return n, nil
		}
		e.cscopePreamble(c, chunk, cont)
	}
}

// cscopePages reports whether this find should stop when the vi screen is
// full. Ex mode and RunEx read to the count line. A find that already paused
// keeps paging when the key that continues it arrives outside runColon.
func (e *Engine) cscopePages(cont *cscopeCont) bool {
	if cont != nil && cont.page {
		return true
	}
	return e.inColon && !e.exLineMode && e.scr.mode != ModeExText
}

// cscopeScreenFull reports whether the messages queued so far fill a vi
// screen, the point at which nvi's vs_scroll waits before the next line.
func (e *Engine) cscopeScreenFull() bool {
	var msgs []queuedMsg
	msgs = append(msgs, e.msgQueue...)
	if e.scr.msg != "" {
		msgs = append(msgs, queuedMsg{text: e.scr.msg, kind: e.scr.msgKind})
	}
	if len(msgs) == 0 {
		return false
	}
	cols := e.scr.cols
	if cols < 2 {
		cols = e.termCols
	}
	rows := e.scr.rows + 1
	if e.scr.rows < 1 {
		rows = e.termH
	}
	a := newMsgArea(rows, cols)
	if live := e.scr.marea; live != nil && !live.waiting() {
		a = live.clone() // the pages before this one
	}
	for _, m := range msgs {
		a.show(m)
	}
	a.finish()
	// exResolve waits on swQuit only once the area is past one line and
	// vs_scroll's line count has reached t_maxrows. Yielding earlier would
	// dismiss the area and leave the find paused with nobody to resume it.
	if a.totalcount < 2 {
		return false
	}
	a.scroll(swQuit)
	return a.waiting()
}

// cscopePreamble shows one fgets chunk from before the count line
// (nvi parse: msgq M_ERR, "%s: \"%s\""). One trailing newline is stripped.
func (e *Engine) cscopePreamble(c *cscopeConn, chunk string, cont *cscopeCont) {
	if i := strings.IndexByte(chunk, '\n'); i >= 0 {
		chunk = chunk[:i]
	}
	cont.noted = true
	e.cscopeMsg(fmt.Sprintf("%s: \"%s\"", c.dir, chunk))
}

// cscopeMsg shows an M_ERR line from a cscope read: on the ex transcript in
// ex, or queued for the vi message area.
func (e *Engine) cscopeMsg(text string) {
	text = e.placeMsg(text)
	if e.scr.mode == ModeExText || e.exLineMode || e.startup {
		e.exEchoMsg(text, MsgError)
		return
	}
	e.queueMsg()
	e.scr.msg, e.scr.msgKind = text, MsgError
}

// cscopeIOErr is nvi parse's io_err: EOF is reported as EIO ("Input/output
// error"), the connection is terminated, and the command fails.
func (e *Engine) cscopeIOErr(c *cscopeConn, cont *cscopeCont, err error) error {
	reason := sysErrText(err)
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		reason = "Input/output error"
	}
	e.dropCscope(c)
	if cont != nil {
		cont.conns = removeConn(cont.conns, c)
		cont.asked = false
		if cont.noted {
			e.queueMsg()
		}
	}
	// The place ("script, N: ") is added by whoever reports a returned
	// error (the batch host, or runColon when colonPlace is set). Putting
	// it on here doubles it. Preamble lines are written by the engine, so
	// those do go through placeMsg.
	return fmt.Errorf("Error: %s: %s", c.dir, reason)
}

func removeConn(conns []*cscopeConn, c *cscopeConn) []*cscopeConn {
	for i, x := range conns {
		if x == c {
			return append(conns[:i], conns[i+1:]...)
		}
	}
	return conns
}

// readFgets reads one cscope line the way fgets(buf, 2048) does: at most
// 2047 bytes, stopping after a newline. Bytes followed by EOF are returned
// with a nil error; the next call returns io.EOF.
func (c *cscopeConn) readFgets() (string, error) {
	const max = 2047
	var buf []byte
	for len(buf) < max {
		b, err := c.out.ReadByte()
		if err != nil {
			if len(buf) > 0 && (errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)) {
				return string(buf), nil
			}
			return "", err
		}
		buf = append(buf, b)
		if b == '\n' {
			break
		}
	}
	return string(buf), nil
}

// discardThroughNewline reads past the rest of a result line that did not
// fit in one fgets buffer (nvi parse's getc loop).
func (c *cscopeConn) discardThroughNewline() error {
	for {
		b, err := c.out.ReadByte()
		if err != nil {
			return err
		}
		if b == '\n' {
			return nil
		}
	}
}

// parseCscopeCount parses nvi's count line, sscanf "cscope: %d lines\n".
// The text has to start at the beginning of the fgets buffer and include
// the newline. A count glued to the end of a long line does not match.
func parseCscopeCount(line string) (int, bool) {
	const prefix = "cscope:"
	if !strings.HasPrefix(line, prefix) {
		return 0, false
	}
	rest := line[len(prefix):]
	i := 0
	for i < len(rest) && (rest[i] == ' ' || rest[i] == '\t') {
		i++
	}
	if i >= len(rest) {
		return 0, false
	}
	sign := 1
	if rest[i] == '+' || rest[i] == '-' {
		if rest[i] == '-' {
			sign = -1
		}
		i++
	}
	start := i
	for i < len(rest) && rest[i] >= '0' && rest[i] <= '9' {
		i++
	}
	if i == start || !strings.HasPrefix(rest[i:], " lines\n") {
		return 0, false
	}
	n, err := strconv.Atoi(rest[start:i])
	if err != nil {
		return 0, false
	}
	return sign * n, true
}

// resumeCscope reads the next screenful of a find paused at the continue
// prompt, or finishes it.
func (e *Engine) resumeCscope(s *screen) {
	cont := e.cscopeCont
	if cont == nil {
		e.dismissArea(s)
		return
	}
	e.cscopeCont = nil
	startExf := s.exf
	// The output goes on where it was, over the prompt.
	if a := s.marea; a != nil {
		a.prompted, a.lcontinue = true, 0
	}
	s.pendingOutput = nil
	s.msg, s.msgKind = "", MsgNone
	err := e.cscopeDrain(cont)
	if errors.Is(err, errCscopePage) {
		e.cscopeCont = cont
		e.exResolve(s, swQuit)
		return
	}
	if err != nil {
		if cont.after != "" {
			err = withDiscard(err)
		}
		e.queueMsg()
		e.scr.msg, e.scr.msgKind = err.Error(), MsgError
		e.exResolve(s, swEx)
		return
	}
	if cont.after != "" {
		e.keepBarMsg()
		defer e.startPages(s)()
		if err2 := e.exExecute(cont.after); err2 != nil {
			e.queueMsg()
			msgs := strings.Split(err2.Error(), "\n")
			e.scr.msg, e.scr.msgKind = msgs[len(msgs)-1], MsgError
		}
	}
	wtype := swEx
	if e.scr != s || e.scr.exf != startExf {
		wtype = swPlain
	}
	if s.marea != nil && s.msg == "" && len(s.pendingOutput) == 0 && len(e.msgQueue) == 0 {
		e.dismissArea(s) // nothing more to show
	}
	e.exResolve(s, wtype)
}

// abortCscopeRead drops the connection a paused find was reading. q at the
// page prompt sets G_INTERRUPTED; nvi's parse does not check that flag, so
// it keeps reading and a child that writes forever never returns. The
// connection is dropped so the editor comes back (D469).
func (e *Engine) abortCscopeRead() {
	cont := e.cscopeCont
	e.cscopeCont = nil
	if cont == nil || len(cont.conns) == 0 || !cont.asked {
		return
	}
	e.dropCscope(cont.conns[0])
}

// parseCscopeResult parses one result line "<file> <context> <lineno> <pattern>"
// (nvi parse). The pattern is the remainder after the line number.
func parseCscopeResult(line string) (file string, lno int64, search string, ok bool) {
	line = strings.TrimRight(line, "\r\n")
	file, rest, ok := nextField(line)
	if !ok {
		return "", 0, "", false
	}
	_, rest, ok = nextField(rest) // context (unused)
	if !ok {
		return "", 0, "", false
	}
	lnoStr, rest, ok := nextField(rest)
	if !ok {
		return "", 0, "", false
	}
	n, err := strconv.ParseInt(lnoStr, 10, 64)
	if err != nil {
		return "", 0, "", false
	}
	// The rest of the line, blanks trimmed from the front, is the search pattern.
	return file, n, strings.TrimLeft(rest, " \t"), true
}

// nextField splits off the first whitespace-delimited field of s and the
// remainder (after the single separating run of blanks).
func nextField(s string) (field, rest string, ok bool) {
	s = strings.TrimLeft(s, " \t")
	if s == "" {
		return "", "", false
	}
	i := strings.IndexAny(s, " \t")
	if i < 0 {
		return s, "", true
	}
	return s[:i], s[i:], true
}

// resolveFile finds name under the connection's search paths and reports whether
// the file is older than the database (nvi csc_file), comparing whole seconds
// as nvi's sb.st_mtime < csc->mtime does. The name returned is the
// search path and the name joined by a '/' with no cleaning, as nvi's parse
// builds it, so a database added as "cscope.out" gives "./m.c" and one added
// as "sub/" gives "sub//m.c". If not found, the name is returned unchanged
// with isOlder false.
func (c *cscopeConn) resolveFile(name string) (path string, isOlder bool) {
	for _, p := range c.paths {
		cand := p + "/" + name
		if info, err := os.Stat(c.fsPath(cand)); err == nil {
			return cand, info.ModTime().Unix() < c.mtime
		}
	}
	return name, false
}

// cscopeSearch positions the cursor at a cscope match in the already-loaded file
// (nvi cscope_search): search for the converted source-line pattern, or, when
// there is no pattern, go to the recorded line number. The cursor lands on the
// first non-blank of the line.
func (e *Engine) cscopeSearch(m tagMatch) error {
	s := e.scr
	var lno int64
	if m.search == "" {
		if m.line < 1 || m.line > s.lineCount() {
			return fmt.Errorf("%s: the tag's line number is past the end of the file", m.file)
		}
		lno = m.line
	} else {
		re, err := compileCscopePattern(cscopeConv(m.search))
		if err != nil {
			return fmt.Errorf("%s: search pattern not found", m.search)
		}
		pos, _, ok := e.searchFrom(re, Pos{Line: 1, Col: -1}, searchFwd)
		if !ok {
			return fmt.Errorf("%s: search pattern not found", m.search)
		}
		lno = pos.Line
	}
	s.cursor = Pos{Line: lno, Col: s.nviNonblank(lno)}
	s.clampCursor()
	return nil
}

// cscopeReSpace is the regex (in vi "magic" BRE syntax) that each blank in a
// cscope source line stands for: any run of blanks and C comments (nvi
// re_cscope_conv's CSCOPE_RE_SPACE). [[:blank:]] is space or tab.
const cscopeReSpace = `\([[:blank:]]\|/\*\([^*]\|\*/\)*\*/\)*`

// cscopeConv converts a cscope source-line pattern into a vi-magic regular
// expression anchored to the whole line, with each blank matching an arbitrary
// run of whitespace/comments (nvi re_cscope_conv). Regex metacharacters in the
// literal text are escaped.
func cscopeConv(pattern string) string {
	var b strings.Builder
	b.WriteByte('^')
	b.WriteString(cscopeReSpace)
	for _, r := range pattern {
		if r == ' ' || r == '\t' {
			b.WriteString(cscopeReSpace)
			continue
		}
		// Escape the characters that are special in vi-magic BRE so the source
		// text matches literally. The remaining ERE metacharacters ( ) | + ? { }
		// are literal when unescaped in BRE, so they are left as-is.
		if strings.ContainsRune(`\^.[]$*`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	b.WriteString(cscopeReSpace)
	b.WriteByte('$')
	return b.String()
}
