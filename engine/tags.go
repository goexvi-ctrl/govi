package engine

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"govi/engine/regex"
)

// Tag support: a ctags-format "tags" file maps identifiers to a file and an ex
// command (a line number or a /pattern/ search) locating the definition.
// :tag, ^] (tag the word under the cursor), and ^T (pop the tag stack) navigate
// it. This mirrors nvi's ex/ex_tag.c.

type tagLoc struct {
	file string
	line int64
	col  int
	tag  string // the tag name (or cscope pattern) whose jump saved this location
	// matches and matchIdx are the tag group that was current when this
	// location was saved (nvi keeps the location in the TAG of its own TAGQ);
	// popping back to the location makes that group current again, so
	// :tagnext / :tagprev keep working after a pop.
	matches  []tagMatch
	matchIdx int
}

// tagMatch is one candidate location produced by :tag or :cscope find (nvi's
// TAG within the head TAGQ). A ctags match carries an ex address (a line number
// or /pattern/); a cscope match carries a source line number and the matching
// source-line text, used as a flexible-whitespace search. :tagnext/:tagprev
// step through a group of matches.
type tagMatch struct {
	file   string
	addr   string // ctags: ex address command
	line   int64  // cscope: source line number
	search string // cscope: source-line text ("" => jump by line number)
	cscope bool
}

// gotoTagMatch switches to m's file (when different) and positions the cursor:
// a cscope match searches for its source line, a ctags match applies its ex
// address (tag names it in an error message). force allows leaving a modified
// buffer; staying in the same file needs no permission (nvi ex_tag_nswitch).
func (e *Engine) gotoTagMatch(m tagMatch, tag string, force bool) error {
	switched := false
	if m.file != "" && m.file != e.scr.name {
		if err := e.checkModified(force, "No write since last change"); err != nil {
			return err
		}
		if err := e.Open(m.file); err != nil {
			return err
		}
		switched = true
	}
	if m.cscope {
		if err := e.cscopeSearch(m); err != nil {
			return err
		}
	} else {
		e.applyTagAddress(m.addr, tag, switched)
	}
	// nvi centers the target line in the screen when the jump changes files
	// (ex_tag_nswitch sets SC_SCR_CENTER; a same-file jump just moves the cursor).
	if switched {
		e.scr.smFillMiddle(e.scr.cursor.Line)
	}
	return nil
}

// tagqPush is nvi's tagq_push (ex/ex_tag.c): switch to the first match of a
// new tag group -- in this screen, or in a new screen for :Tag -- and push the
// location being left onto the tag stack, with the group that was current
// there. Nothing is pushed when the switch fails (a modified buffer). A failed
// search in the target file is only reported (nvi ignores ctag_search's
// result), so the jump still counts. When the jump starts from no file or a
// temporary file (vi -t), there is nothing to return to and the saved
// location is the target itself, so a ^T stays put.
func (e *Engine) tagqPush(tag string, matches []tagMatch, force, newScreen bool) error {
	s := e.scr
	saved := tagLoc{
		file: s.name, line: s.cursor.Line, col: s.cursor.Col, tag: tag,
		matches: s.tagMatches, matchIdx: s.tagMatchIdx,
	}
	istmp := s.name == "" || (s.tempFile && !newScreen)
	m := matches[0]
	if newScreen {
		// ex_tag_Nswitch: the new screen gets a copy of this screen's tag
		// stack (screen_init -> ex_tag_copy), and the push happens there.
		if err := e.editNewScreen(m.file); err != nil {
			return err
		}
		if m.cscope {
			if err := e.cscopeSearch(m); err != nil {
				return err
			}
		} else {
			e.applyTagAddress(m.addr, tag, true)
		}
		e.scr.smFillMiddle(e.scr.cursor.Line)
	} else if err := e.gotoTagMatch(m, tag, force); err != nil {
		return err
	}
	ns := e.scr
	if istmp {
		saved.file, saved.line, saved.col = ns.name, ns.cursor.Line, ns.cursor.Col
	}
	ns.tagStack = append(ns.tagStack[:len(ns.tagStack):len(ns.tagStack)], saved)
	ns.tagMatches, ns.tagMatchIdx = matches, 0
	return nil
}

// tagPopTo is nvi's tag_pop: return to the saved location tagStack[k] and drop
// it and everything pushed after it, making its tag group current again.
// Leaving a modified buffer for another file needs force or autowrite (nvi
// file_m1); a location in the current file needs no permission.
func (e *Engine) tagPopTo(k int, force bool) error {
	s := e.scr
	loc := s.tagStack[k]
	if loc.file != "" && loc.file != s.name {
		if err := e.checkModified(force, "No write since last change"); err != nil {
			return err
		}
		if err := e.Open(loc.file); err != nil {
			return err
		}
		s = e.scr
	}
	s.cursor = Pos{Line: clampLine(s, loc.line), Col: loc.col}
	s.clampCursor()
	s.tagStack = s.tagStack[:k]
	s.tagMatches, s.tagMatchIdx = loc.matches, loc.matchIdx
	if k == 0 {
		s.tagMatches, s.tagMatchIdx = nil, 0
	}
	return nil
}

// exTagNext implements :tagn[ext] -- move to the next match of the current tag
// group (nvi ex_tag_next).
func (e *Engine) exTagNext(c *exCmd) error {
	s := e.scr
	if len(s.tagMatches) == 0 {
		return e.infoFail(tagStackEmptyMsg) // nvi tag_msg TAG_EMPTY, M_INFO
	}
	if s.tagMatchIdx+1 >= len(s.tagMatches) {
		return fmt.Errorf("Already at the last tag of this group")
	}
	if err := e.gotoTagMatch(s.tagMatches[s.tagMatchIdx+1], e.curTagName(), c.force); err != nil {
		return err
	}
	s.tagMatchIdx++
	return nil
}

// exTagPrev implements :tagp[rev] -- move to the previous match of the current
// tag group (nvi ex_tag_prev).
func (e *Engine) exTagPrev(c *exCmd) error {
	s := e.scr
	if len(s.tagMatches) == 0 {
		// nvi ex_tag_prev reports it (M_INFO) and succeeds, unlike
		// :tagnext, so a script goes on.
		s.msg, s.msgKind = tagStackEmptyMsg, MsgInfo
		return nil
	}
	if s.tagMatchIdx <= 0 {
		return fmt.Errorf("Already at the first tag of this group")
	}
	if err := e.gotoTagMatch(s.tagMatches[s.tagMatchIdx-1], e.curTagName(), c.force); err != nil {
		return err
	}
	s.tagMatchIdx--
	return nil
}

// curTagName is the tag of the current group (nvi tqp->tag): the name saved
// with the newest stack entry.
func (e *Engine) curTagName() string {
	if n := len(e.scr.tagStack); n > 0 {
		return e.scr.tagStack[n-1].tag
	}
	return ""
}

// exTagTop implements :tagt[op][!] -- discard the whole tag stack and return
// to the oldest saved location (nvi ex_tag_top).
func (e *Engine) exTagTop(c *exCmd) error {
	if len(e.scr.tagStack) == 0 {
		return e.infoFail(tagStackEmptyMsg) // nvi tag_msg TAG_EMPTY, M_INFO
	}
	return e.tagPopTo(0, c.force)
}

// exTagPop implements :tagp[op][!] [number | file] (nvi ex_tag_pop), the
// ex-command form of ^T. With no argument it pops one entry. A number pops to
// that entry as :display tags numbers them (1 is the current one, so 1 pops
// one entry, like 2, as in nvi). A file argument pops to the newest saved
// location whose file's last path component starts with it.
func (e *Engine) exTagPop(c *exCmd) error {
	s := e.scr
	args := strings.Fields(c.arg)
	if len(args) > 1 {
		return errors.New("Usage: tagp[op][!] [number | file]")
	}
	n := len(s.tagStack)
	if n == 0 {
		return e.infoFail(tagStackEmptyMsg) // nvi tag_msg TAG_EMPTY, M_INFO
	}
	if len(args) == 0 {
		return e.tagPopTo(n-1, c.force)
	}
	arg := args[0]
	if off, err := strconv.ParseInt(arg, 10, 64); err == nil {
		switch {
		case off < 1:
			return nil
		case off <= 2:
			return e.tagPopTo(n-1, c.force)
		case off <= int64(n)+1:
			return e.tagPopTo(n+1-int(off), c.force)
		}
		// nvi gives this message only from n+3 on; for n+2 its loop runs
		// off the queue (undefined behavior, it does nothing visible).
		return fmt.Errorf("Less than %s entries on the tags stack; use :display t[ags]", arg)
	}
	for k := n - 1; k >= 0; k-- {
		base := s.tagStack[k].file
		if i := strings.LastIndexByte(base, '/'); i >= 0 {
			base = base[i+1:]
		}
		if strings.HasPrefix(base, arg) {
			return e.tagPopTo(k, c.force)
		}
	}
	return fmt.Errorf("No file %s on the tags stack to return to; use :display t[ags]", arg)
}

// exTag implements :tag[!] [name] and :Tag (nvi ex_tag_push): one optional
// word. With no name the previous tag is looked up again. The name is cut to
// taglength characters and remembered even when it is not found.
func (e *Engine) exTag(c *exCmd) error {
	args := strings.Fields(c.arg)
	if len(args) > 1 {
		return errors.New("Usage: [Tt]a[g][!] [string]")
	}
	name := ""
	if len(args) == 1 {
		name = args[0]
	}
	return e.tagPush(name, c.force, c.newScreen)
}

// tagPush is nvi's ex_tag_push for :tag and ^]: name "" means the previous
// tag (exp->tag_last).
func (e *Engine) tagPush(name string, force, newScreen bool) error {
	s := e.scr
	if name == "" {
		if s.lastTag == "" {
			return errors.New("No previous tag entered")
		}
		name = s.lastTag
	} else {
		if tl := s.opts.Int("taglength"); tl > 0 {
			if r := []rune(name); len(r) > tl {
				name = string(r[:tl])
			}
		}
		s.lastTag = name
	}
	matches, err := e.lookupTagAll(name)
	if err != nil {
		return err
	}
	return e.tagqPush(name, matches, force, newScreen)
}

// tagJumpWord implements ^]: jump to the tag named by the word under the
// cursor (nvi v_tagpush: an unforced :tag).
func (e *Engine) tagJumpWord() error {
	// nvi's ^] is V_KEYW: v_cmd takes the keyword with v_curword, which
	// moves the cursor to it, and v_tagpush runs :tag on it unexpanded
	// (vi/v_ex.c), so on "-foo" the tag is "-foo".
	kw, col, ok := e.scr.curWord()
	if !ok {
		return e.curWordErr()
	}
	e.scr.cursor.Col = col
	return e.tagPush(string(kw), false, false)
}

// StartupTag is nvi's ex_tag_first, the -t option (common/main.c): the tag is
// looked up before any file is loaded. When it is found, its file is the
// first file edited, the command-line files (if any) follow it in the
// argument list, and true is returned. Otherwise the error is returned and the caller
// edits the files as usual.
func (e *Engine) StartupTag(tag string, files []string) (bool, error) {
	if err := e.tagPush(tag, false, false); err != nil {
		return false, err
	}
	if e.scr.name == "" {
		return false, nil
	}
	// With no file arguments there is no argument list (nvi leaves
	// sp->argv NULL: ":args" says "No file list to display").
	e.scr.argv, e.scr.argIdx = nil, 0
	if len(files) > 0 {
		e.scr.argv = append([]string{e.scr.name}, files...)
	}
	return true, nil
}

// ShowError puts msg on the message line as an error (the host reports a
// startup failure that should outlive the first file's load message). An
// error of several messages, one per line, shows them joined with "; ".
func (e *Engine) ShowError(msg string) {
	e.scr.msg, e.scr.msgKind = strings.ReplaceAll(msg, "\n", "; "), MsgError
}

// applyTagAddress positions the cursor per a tag's ex command, nvi's
// ctag_search: a line number (anything starting with a digit, read like
// atoi) or a /pattern/ (or ?pattern?) search. Either lands on the line's
// first nonblank. A failure is reported with the tag's name and leaves the
// cursor where it is.
//
// switched says the jump entered the tag's file, whose status line is then
// shown after a failure (see tagAddrErr).
func (e *Engine) applyTagAddress(excmd, tag string, switched bool) {
	excmd = strings.TrimSpace(excmd)
	if excmd == "" {
		return
	}
	if excmd[0] >= '0' && excmd[0] <= '9' {
		i := 0
		for i < len(excmd) && excmd[i] >= '0' && excmd[i] <= '9' {
			i++
		}
		n, err := strconv.ParseInt(excmd[:i], 10, 64)
		if err != nil || n < 1 || n > e.scr.store.Lines() {
			e.tagAddrErr(tag+": the tag's line number is past the end of the file", switched)
			return
		}
		e.scr.cursor = Pos{Line: n, Col: e.scr.nviNonblank(n)}
		e.scr.clampCursor()
		return
	}
	if len(excmd) >= 2 && (excmd[0] == '/' || excmd[0] == '?') {
		e.tagSearch(excmd, tag, switched)
	}
}

// tagAddrErr reports a tag address that failed in the tag's file. When the
// jump switched files, nvi shows the error and then the new file's status
// line, two messages (ex_tag_nswitch: the error is queued before vs_resolve
// shows the status): "; "-joined on the status row after ^], a "Press any
// key" listing after a colon command. So in vi the error is queued ahead of
// the status line; in ex mode it replaces it.
func (e *Engine) tagAddrErr(msg string, switched bool) {
	s := e.scr
	if switched && s.msg != "" && s.msg == e.statusMsg && s.mode != ModeExText {
		e.msgQueue = append(e.msgQueue, queuedMsg{msg, MsgError})
		return
	}
	s.msg, s.msgKind = msg, MsgError
}

// tagSearch positions the cursor on the line matching a ctags /pattern/ (or
// ?pattern?) address, following nvi (ctag_search, re_tag_conv, SEARCH_TAG):
// the pattern is literal text apart from a leading ^ and a trailing $, the
// user's RE and case options do not apply, the whole file is searched from
// line 1 regardless of wrapscan, and when the exact pattern misses, nvi's
// cheap fallback retries with the pattern cut at the last '(' (a C function
// whose argument list changed since ctags ran). The cursor lands on the
// line's first nonblank, not the pattern start ("Tags move to the first
// non-blank"), and the converted pattern becomes the saved search pattern (so
// n repeats it), as nvi's re_compile does.
func (e *Engine) tagSearch(excmd, tag string, switched bool) {
	pat := tagConvPattern(excmd)
	find := func(p string) (Pos, bool) {
		re, err := regex.Compile(p, regex.Options{Magic: true})
		if err != nil {
			return Pos{}, false
		}
		// Col -1: include a match at line 1 column 0 (nvi SEARCH_FIRST).
		pos, _, ok := e.searchFrom(re, Pos{Line: 1, Col: -1}, searchFwd)
		return pos, ok
	}
	pos, ok := find(pat)
	if !ok {
		if i := strings.LastIndexByte(pat, '('); i > 0 {
			pos, ok = find(pat[:i])
		}
	}
	if !ok {
		e.tagAddrErr(tag+": search pattern not found", switched)
		return
	}
	e.scr.lastPattern = pat
	e.scr.lastSearchDir = searchFwd
	e.scr.cursor = Pos{Line: pos.Line, Col: e.scr.nviNonblank(pos.Line)}
	e.scr.clampCursor()
}

// tagConvPattern converts a ctags search command (delimiters included) to a
// search pattern, nvi's re_tag_conv: strip the surrounding delimiters, keep a
// leading ^ and trailing $ magic, drop the backslashes ctags inserts to
// escape delimiter characters, and escape every other magic character.
func tagConvPattern(excmd string) string {
	p := excmd
	if n := len(p); n > 0 && (p[n-1] == '/' || p[n-1] == '?') {
		p = p[:n-1]
	}
	lastDollar := false
	if n := len(p); n > 0 && p[n-1] == '$' {
		lastDollar = true
		p = p[:n-1]
	}
	if len(p) > 0 && (p[0] == '/' || p[0] == '?') {
		p = p[1:]
	}
	var b strings.Builder
	i := 0
	if len(p) > 0 && p[0] == '^' {
		b.WriteByte('^')
		i = 1
	}
	for ; i < len(p); i++ {
		c := p[i]
		if c == '\\' && i+1 < len(p) && (p[i+1] == '/' || p[i+1] == '?') {
			i++
			c = p[i]
		} else if strings.IndexByte("^.[]$*", c) >= 0 {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	if lastDollar {
		b.WriteByte('$')
	}
	return b.String()
}

// tagStackEmptyMsg is nvi's TAG_EMPTY message (ex_tag.c tag_msg), an M_INFO
// message: a script does not show it.
const tagStackEmptyMsg = "The tags stack is empty"

// tagPop implements ^T: return to the location saved by the most recent tag
// jump (nvi v_tagpop, an unforced :tagpop).
func (e *Engine) tagPop() error {
	if len(e.scr.tagStack) == 0 {
		return &infoErr{tagStackEmptyMsg} // M_INFO: not in inverse video
	}
	return e.tagPopTo(len(e.scr.tagStack)-1, false)
}

// lookupTagAll searches the tags files for name, returning every matching
// entry (across all files), so :tagnext/:tagprev can step through tags with
// more than one definition (nvi ctag_slist).
//
// When nothing matches, a tags file that could not be read is reported after
// "tag not found" (ctag_slist: "Error: name: reason"), once per file until it
// is read again or the tags option is set; the messages are separated by
// newlines in the error.
func (e *Engine) lookupTagAll(name string) ([]tagMatch, error) {
	tl := e.scr.opts.Int("taglength")
	opt := e.scr.opts.Str("tags")
	if opt != e.tagWarnOpt {
		e.tagWarnOpt, e.tagWarned = opt, nil
	}
	var matches []tagMatch
	type tagFileErr struct {
		path string
		err  error
	}
	var failed []tagFileErr
	for _, tagsPath := range strings.Fields(opt) {
		data, err := os.ReadFile(e.resolvePath(tagsPath))
		if err != nil {
			failed = append(failed, tagFileErr{tagsPath, fileSysErr(tagsPath, err)})
			continue
		}
		delete(e.tagWarned, tagsPath)
		for _, ent := range ctagSearchFile(data, name, tl) {
			matches = append(matches, tagMatch{
				file: e.tagFilePath(tagsPath, ent[0]),
				addr: stripTagComment(ent[1]),
			})
		}
	}
	if len(matches) == 0 {
		msgs := []string{name + ": tag not found"}
		for _, f := range failed {
			if !e.tagWarned[f.path] {
				msgs = append(msgs, f.err.Error())
				if e.tagWarned == nil {
					e.tagWarned = map[string]bool{}
				}
				e.tagWarned[f.path] = true
			}
		}
		return nil, errors.New(strings.Join(msgs, "\n"))
	}
	return matches, nil
}

// tagFilePath is nvi's ctag_file: a relative file name that does not exist
// (relative to the current directory) is looked up relative to the tags
// file's directory, and used from there if it exists there.
func (e *Engine) tagFilePath(tagsPath, name string) string {
	if name == "" || name[0] == '/' {
		return name
	}
	if _, err := os.Stat(e.resolvePath(name)); err == nil {
		return name
	}
	i := strings.LastIndexByte(tagsPath, '/')
	if i <= 0 {
		return name
	}
	cand := tagsPath[:i] + "/" + name
	if _, err := os.Stat(e.resolvePath(cand)); err == nil {
		return cand
	}
	return name
}

// ctagSearchFile is nvi's ctag_sfile: find the entries for tname in a tags
// file the way nvi does -- a binary search, which assumes the file is sorted,
// then a linear scan from there -- and return each entry's file name and
// address. Fields are separated by a tab or a space; the address is the rest
// of the line. With taglength tl > 0 only the first tl characters of the
// names are compared. A last line without a newline is not read, and a line
// with too few fields is skipped (nvi reports it as corrupted).
func ctagSearchFile(data []byte, tname string, tl int) [][2]string {
	back := len(data)
	front := ctagBinarySearch(data, tname, 0, back)
	front = ctagLinearSearch(data, tname, front, back, tl)
	if front < 0 {
		return nil
	}
	cut := func(s string) string {
		if tl > 0 && len(s) > tl {
			return s[:tl]
		}
		return s
	}
	var out [][2]string
	for {
		nl := bytes.IndexByte(data[front:], '\n')
		if nl < 0 {
			break
		}
		line := string(data[front : front+nl])
		front += nl + 1
		i := strings.IndexAny(line, "\t ")
		if i < 0 {
			continue
		}
		cname, rest := line[:i], line[i+1:]
		j := strings.IndexAny(rest, "\t ")
		if j < 0 || j == len(rest)-1 {
			continue
		}
		if cut(tname) != cut(cname) {
			break
		}
		out = append(out, [2]string{rest[:j], rest[j+1:]})
	}
	return out
}

// ctagCompare is nvi's compare: s1 against the tag name starting at data[p]
// (ended by a tab, a space or back). A prefix of the name is LESS (-1), a
// longer s1 is GREATER (1).
func ctagCompare(s1 string, data []byte, p, back int) int {
	i := 0
	for ; i < len(s1) && p < back && data[p] != '\t' && data[p] != ' '; i, p = i+1, p+1 {
		if s1[i] != data[p] {
			if s1[i] < data[p] {
				return -1
			}
			return 1
		}
	}
	if i < len(s1) {
		return 1
	}
	if p < back && data[p] != '\t' && data[p] != ' ' {
		return -1
	}
	return 0
}

// ctagSkipLine is nvi's SKIP_PAST_NEWLINE.
func ctagSkipLine(data []byte, p, back int) int {
	for p < back {
		c := data[p]
		p++
		if c == '\n' {
			break
		}
	}
	return p
}

// ctagBinarySearch is nvi's binary_search: the start of a line at or before
// the first line whose tag matches s.
func ctagBinarySearch(data []byte, s string, front, back int) int {
	p := ctagSkipLine(data, front+(back-front)/2, back)
	for p != back {
		if ctagCompare(s, data, p, back) == 1 {
			front = p
		} else {
			back = p
		}
		p = ctagSkipLine(data, front+(back-front)/2, back)
	}
	return front
}

// ctagLinearSearch is nvi's linear_search: the first line from front whose
// tag matches s, or -1 once a line sorts after it.
func ctagLinearSearch(data []byte, s string, front, back, tl int) int {
	for front < back {
		end := back
		if tl > 0 && back-front > tl {
			end = front + tl
		}
		switch ctagCompare(s, data, front, end) {
		case 0:
			return front
		case -1:
			return -1
		}
		front = ctagSkipLine(data, front, back)
	}
	return -1
}

// stripTagComment removes a trailing ";\"" extension-field comment that modern
// ctags append to the ex command.
func stripTagComment(s string) string {
	if i := strings.Index(s, ";\""); i >= 0 {
		return s[:i]
	}
	return s
}
