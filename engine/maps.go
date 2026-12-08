package engine

import (
	"fmt"
	"strings"
)

// Maps and abbreviations (nvi's seq machinery, common/seq.c, ex/ex_map.c).
//
// A map replaces a typed key sequence with another in command mode (:map) or
// insert mode (:map!). An abbreviation replaces a just-typed word in insert
// mode (:abbreviate). Map expansion happens in the engine's input path, ahead
// of the vi state machine. Maps are non-remapping (the right-hand side is sent
// literally), which covers ordinary use; full recursive remapping is a later
// refinement.

type mapTable struct {
	command map[string]string // :map  (command mode)
	insert  map[string]string // :map! (insert mode)
	abbrev  map[string]string // :abbreviate (insert mode, on word break)
}

func newMapTable() mapTable {
	return mapTable{
		command: map[string]string{},
		insert:  map[string]string{},
		abbrev:  map[string]string{},
	}
}

// --- ex commands ---

func (e *Engine) exMap(c *exCmd) error {
	lhs, rhs, ok := splitMapWords(c.arg)
	if !ok {
		return nil // listing maps is not yet supported; treat as a no-op query
	}
	table := e.scr.maps.command
	if c.force {
		table = e.scr.maps.insert
	}
	table[string(decodeKeys(lhs))] = rhs
	return nil
}

func (e *Engine) exUnmap(c *exCmd) error {
	lhs, _, _ := splitMapWords(c.arg)
	if lhs == "" {
		return fmt.Errorf("unmap: missing argument")
	}
	key := string(decodeKeys(lhs))
	if c.force {
		delete(e.scr.maps.insert, key)
	} else {
		delete(e.scr.maps.command, key)
	}
	return nil
}

func (e *Engine) exAbbreviate(c *exCmd) error {
	lhs, rhs, ok := splitMapArg(c.arg)
	if !ok {
		return nil
	}
	e.scr.maps.abbrev[lhs] = rhs
	return nil
}

func (e *Engine) exUnabbreviate(c *exCmd) error {
	lhs := strings.TrimSpace(c.arg)
	if lhs == "" {
		return fmt.Errorf("unabbreviate: missing argument")
	}
	delete(e.scr.maps.abbrev, lhs)
	return nil
}

// splitMapArg splits "lhs rhs" on the first run of whitespace. ok is false when
// there is no rhs (a query/list form).
func splitMapArg(arg string) (lhs, rhs string, ok bool) {
	arg = strings.TrimLeft(arg, " \t")
	i := strings.IndexAny(arg, " \t")
	if i < 0 {
		return arg, "", false
	}
	lhs = arg[:i]
	rhs = strings.TrimLeft(arg[i:], " \t")
	return lhs, rhs, rhs != ""
}

// splitMapWords splits a map argument as nvi's "W" syntax does (ex/ex.c):
// a word ended by a blank, then, past the blanks, the rest of the argument
// with its trailing blanks. In both a ^V quotes the next character and is
// dropped, so "map x :s/a/b/^V^M" keeps its <carriage-return> (D160) and
// "map ^V^A dd" maps ^A. ok is false when there is no rhs.
func splitMapWords(arg string) (lhs, rhs string, ok bool) {
	r := []rune(arg)
	i := 0
	blank := func() bool { return r[i] == ' ' || r[i] == '\t' }
	for i < len(r) && blank() {
		i++
	}
	var l []rune
	for ; i < len(r) && !blank(); i++ {
		if r[i] == 0x16 && i+1 < len(r) {
			i++
		}
		l = append(l, r[i])
	}
	for i < len(r) && blank() {
		i++
	}
	var rr []rune
	for ; i < len(r); i++ {
		if r[i] == 0x16 && i+1 < len(r) {
			i++
		}
		rr = append(rr, r[i])
	}
	return string(l), string(rr), len(rr) > 0
}

// decodeKeys converts caret notation (^X, ^[, ^?) into the control runes it
// denotes, leaving other characters literal.
func decodeKeys(s string) []rune {
	r := []rune(s)
	var out []rune
	for i := 0; i < len(r); i++ {
		if r[i] == '^' && i+1 < len(r) {
			c := r[i+1]
			switch {
			case c >= '@' && c <= '_':
				out = append(out, c&0x1f)
				i++
				continue
			case c == '?':
				out = append(out, 0x7f)
				i++
				continue
			}
		}
		out = append(out, r[i])
	}
	return out
}

// --- input-path map expansion ---

func (e *Engine) activeMapTable() map[string]string {
	switch e.scr.mode {
	case ModeCommand:
		return e.scr.maps.command
	case ModeInsert, ModeReplace:
		return e.scr.maps.insert
	}
	return nil
}

// handleKeyEvent is the entry point for a key from Input. A key that stands
// for a character -- a plain rune, a control key, <Enter>, <Escape>,
// <Backspace>, <Tab> -- flows through map expansion, so a map whose lhs is a
// quoted control character fires (D161). Keys with no character (arrows,
// function keys, Alt-modified keys) flush any partial map and dispatch
// directly.
func (e *Engine) handleKeyEvent(ev KeyEvent) {
	if _, ok := mapKeyRune(ev); !ok {
		e.flushMapPending()
		e.dispatchKey(ev)
		return
	}
	if len(e.mapPending) == 0 && len(e.activeMapTable()) == 0 {
		e.dispatchTyped(ev)
		return
	}
	e.mapPending = append(e.mapPending, ev)
	e.resolveMap(false)
}

// mapKeyRune returns the character a key stands for when it is matched
// against a map's lhs: the rune itself, ^A for Ctrl-A, ^M for <Enter>, ^[
// for <Escape>, ^H for <Backspace>, ^I for <Tab>. ok is false for keys that
// are no character.
func mapKeyRune(ev KeyEvent) (rune, bool) {
	if ev.Mods&ModAlt != 0 {
		return 0, false
	}
	switch ev.Key {
	case KeyNone:
		if ev.Mods&ModCtrl != 0 {
			if ev.Rune == '?' {
				return 0x7f, true
			}
			return ctrlRune(ev)
		}
		return ev.Rune, true
	case KeyEnter:
		return '\r', true
	case KeyEscape:
		return 0x1b, true
	case KeyBackspace:
		return '\b', true
	case KeyTab:
		return '\t', true
	}
	return 0, false
}

// dispatchTyped dispatches a typed key that no map took, as it was typed.
func (e *Engine) dispatchTyped(ev KeyEvent) {
	if ev.Key == KeyNone && ev.Mods&(ModCtrl|ModAlt) == 0 {
		e.dispatchRune(ev.Rune)
		return
	}
	e.dispatchKey(ev)
}

// mapSuppressed reports whether the next key is read without maps. nvi maps
// a key only when the reader asks for it (common/key.c v_event_get,
// EC_MAPCOMMAND / EC_MAPINPUT): vi/vi.c v_cmd reads the command key, the
// key after a count or buffer, and a motion's first key with EC_MAPCOMMAND,
// but the buffer name after '"' and the @ buffer name (V_RBUF), the
// character of f F t T m ' ` and # (V_CHAR), the second key of [[ ]] and ZZ
// and the keys after z with no flags; vi/v_replace.c reads r's character
// unmapped; and in text input a ^V quotes the next key, which turns
// EC_MAPINPUT off (vi/v_txt.c K_VLNEXT). The :s///c answer and the text of
// an ex a/i/c are read with no flags too (ex/ex_subst.c, ex/ex_txt.c).
// D164, D161.
func (e *Engine) mapSuppressed() bool {
	if e.scr.subConfirm != nil || e.scr.exInput != nil {
		return true
	}
	m := e.vi
	switch e.scr.mode {
	case ModeCommand:
		return !m.inserting && (m.awaitReg || m.pending != 0)
	case ModeInsert, ModeReplace:
		return m.inserting && m.literalNext
	}
	return false
}

// resolveMap consumes mapPending: while the buffer is a strict prefix of some
// map it waits (unless forced by a timeout); otherwise it expands the longest
// map that is a prefix of the buffer, or, if none, flushes the leading key to
// the editor and retries.
func (e *Engine) resolveMap(forced bool) {
	for len(e.mapPending) > 0 {
		table := e.activeMapTable()
		if len(table) == 0 {
			e.flushMapPending()
			return
		}
		if !e.mapSuppressed() {
			s := pendingString(e.mapPending)
			if isStrictPrefixOfSome(table, s) && !forced {
				return // ambiguous: wait for more input or a timeout
			}
			if lhs := longestPrefixMap(table, s); lhs != "" {
				rhs := table[lhs]
				e.mapPending = append([]KeyEvent(nil), e.mapPending[len([]rune(lhs)):]...)
				e.replay(decodeKeys(rhs), true)
				forced = false
				continue
			}
		}
		first := e.mapPending[0]
		e.mapPending = e.mapPending[1:]
		e.dispatchTyped(first)
		forced = false
	}
}

// maxLHSLen is the length in runes of the longest lhs in table.
func maxLHSLen(table map[string]string) int {
	n := 0
	for lhs := range table {
		if l := len([]rune(lhs)); l > n {
			n = l
		}
	}
	return n
}

// pendingString is the text of the keys held in mapPending.
func pendingString(evs []KeyEvent) string {
	rs := make([]rune, 0, len(evs))
	for _, ev := range evs {
		r, _ := mapKeyRune(ev)
		rs = append(rs, r)
	}
	return string(rs)
}

// longestPrefixMap returns the longest map LHS that is a prefix of s, or "".
func longestPrefixMap(table map[string]string, s string) string {
	best := ""
	for lhs := range table {
		if len(lhs) <= len(s) && strings.HasPrefix(s, lhs) && len(lhs) > len(best) {
			best = lhs
		}
	}
	return best
}

func (e *Engine) flushMapPending() {
	pend := e.mapPending
	e.mapPending = nil
	e.queuedKeys += len(pend)
	for _, ev := range pend {
		e.queuedKeys--
		e.dispatchTyped(ev)
	}
}

// replayRunes dispatches a run of queued input (a map RHS, an executed @
// buffer, pasted text), maintaining the count of keys still waiting so a
// command can consult keysWaiting (nvi KEYS_WAITING).
func (e *Engine) replayRunes(rs []rune) { e.replay(rs, false) }

// replay dispatches rs; mapped marks them as a map's expansion (nvi pushes
// those with CH_MAPPED). While each rune runs, curMapped tells whether it is
// a mapped key and mappedNext whether the key after it is one: the next of
// rs, or the caller's next key once rs is used up. A failed command stops a
// mapped replay (flushMapped, D254).
func (e *Engine) replay(rs []rune, mapped bool) {
	outer, outerCur := e.mappedNext, e.curMapped
	e.queuedKeys += len(rs)
	for i, r := range rs {
		if e.atAbort || mapped && e.flushMapped {
			e.queuedKeys -= len(rs) - i
			break
		}
		e.queuedKeys--
		e.mappedNext = mapped && i+1 < len(rs) || i+1 == len(rs) && outer
		e.curMapped = mapped
		e.dispatchRune(r)
	}
	e.mappedNext, e.curMapped = outer, outerCur
	if !outer {
		e.flushMapped = false // the next key is not a mapped one
	}
}

// replayAtBuffer dispatches the keys of an @ buffer. nvi's v_at pushes them
// onto the input queue without CH_MAPPED, where maps apply to them as to
// typed keys (D280). A map lhs must lie within the buffer: its end resolves
// a pending prefix as a timeout would.
func (e *Engine) replayAtBuffer(rs []rune) {
	outer, outerCur := e.mappedNext, e.curMapped
	e.queuedKeys += len(rs)
	for i := 0; i < len(rs); {
		if e.atAbort {
			e.queuedKeys -= len(rs) - i
			break
		}
		if table := e.activeMapTable(); len(table) > 0 && !e.mapSuppressed() {
			end := len(rs)
			if n := i + maxLHSLen(table); n < end {
				end = n
			}
			if lhs := longestPrefixMap(table, string(rs[i:end])); lhs != "" {
				n := len([]rune(lhs))
				e.queuedKeys -= n
				i += n
				e.mappedNext = i == len(rs) && outer
				e.replay(decodeKeys(table[lhs]), true)
				continue
			}
		}
		e.queuedKeys--
		i++
		e.mappedNext = i == len(rs) && outer
		e.curMapped = false
		e.dispatchRune(rs[i-1])
	}
	e.mappedNext, e.curMapped = outer, outerCur
	if !outer {
		e.flushMapped = false
	}
}

// viCommandFailed is nvi's vi/vi.c err: path for a vi command that failed.
func (e *Engine) viCommandFailed() { e.flushMappedKeys("Vi command failed: mapped keys discarded") }

// flushMappedKeys discards the mapped keys queued right after a command that
// failed (nvi v_event_flush(sp, CH_MAPPED) in vi/vi.c and ex/ex.c ex_cmd),
// reporting it with msg (M_BERR: only the bell unless verbose is set). Keys
// typed ahead or pushed by @ are not mapped and still run (D254).
func (e *Engine) flushMappedKeys(msg string) {
	if !e.mappedNext {
		return
	}
	e.flushMapped = true
	s := e.scr
	switch {
	case !s.opts.Bool("verbose"):
		e.fe.Bell()
	case s.msg != "":
		s.msg, s.msgKind = s.msg+"; "+msg, MsgError
	default:
		s.msg, s.msgKind = msg, MsgError
	}
}

// mappedKeysWaiting reports whether the next key queued is part of a map's
// expansion (nvi MAPPED_KEYS_WAITING, common/key.h): a command run from the
// middle of a map does not re-log the cursor for undo (vi/v_itxt.c
// LOG_CORRECT).
func (e *Engine) mappedKeysWaiting() bool { return e.mappedNext }

// keysWaiting reports whether more input is already queued ahead of the
// command being executed: replay runes still to dispatch, or typed input held
// back by an ambiguous map prefix (nvi KEYS_WAITING).
func (e *Engine) keysWaiting() bool {
	return e.queuedKeys > 0 || len(e.mapPending) > 0
}

// mapTimeout resolves a pending ambiguous map when the input wait elapses.
func (e *Engine) mapTimeout() { e.resolveMap(true) }

func isStrictPrefixOfSome(table map[string]string, s string) bool {
	for lhs := range table {
		if len(lhs) > len(s) && strings.HasPrefix(lhs, s) {
			return true
		}
	}
	return false
}

// dispatchRune converts a rune (possibly a control code from a map RHS) into a
// key event and dispatches it to the mode handler.
func (e *Engine) dispatchRune(r rune) {
	switch {
	case r == 0x1b:
		e.dispatchKey(KeyEvent{Key: KeyEscape})
	case r == '\n' && e.atBufferRunes:
		e.dispatchKey(KeyEvent{Rune: 'j', Mods: ModCtrl}) // ^J (D039)
	case r == '\r' || r == '\n':
		e.dispatchKey(KeyEvent{Key: KeyEnter})
	case r == 0x08:
		e.dispatchKey(KeyEvent{Key: KeyBackspace}) // ^H
	case r == 0x7f:
		e.dispatchKey(KeyEvent{Rune: 0x7f}) // ^? (DEL): rejected in command mode
	case r == '\t':
		e.dispatchKey(KeyEvent{Rune: '\t'})
	case r < 0x20:
		e.dispatchKey(KeyEvent{Rune: r + 0x60, Mods: ModCtrl}) // ^A (1) -> 'a'+Ctrl
	default:
		e.dispatchKey(KeyEvent{Rune: r})
	}
}

// --- abbreviations ---

// maybeExpandAbbrev is called in insert mode when a word-breaking key is typed.
// If the word immediately before the cursor is an abbreviation, it is replaced.
// It returns the replaced word and its replacement (word is nil when nothing
// was expanded).
func (e *Engine) maybeExpandAbbrev() (word, repl []rune) {
	s := e.scr
	if len(s.maps.abbrev) == 0 {
		return nil, nil
	}
	line := s.lineRunes(s.cursor.Line)
	col := clampIdx(s.cursor.Col, len(line))
	start := col
	for start > 0 && isWordRune(line[start-1]) {
		start--
	}
	if start == col {
		return nil, nil
	}
	rhs, ok := s.maps.abbrev[string(line[start:col])]
	if !ok {
		return nil, nil
	}
	word = cloneR(line[start:col])
	repl = decodeKeys(rhs)
	nl := append(append(cloneR(line[:start]), repl...), line[col:]...)
	s.setLine(s.cursor.Line, nl)
	s.cursor.Col = start + len(repl)
	return word, repl
}

// bellCounter is the engine's view of its frontend: it counts the bells rung
// (Engine.bells) and passes everything through.
type bellCounter struct {
	Frontend
	e *Engine
}

func (b bellCounter) Bell() {
	b.e.bells++
	b.Frontend.Bell()
}
