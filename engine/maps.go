package engine

import (
	"errors"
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
	m := e.scr.maps.command
	if c.force {
		m = e.scr.maps.insert
	}
	if _, ok := m[key]; !ok {
		// nvi ex_unmap: an M_INFO message, and the command fails, so a
		// script stops there (silently) (D321).
		return e.infoFail(`"` + lhs + `" isn't currently mapped`)
	}
	delete(m, key)
	return nil
}

// exAbbreviate defines an abbreviation. Its argument is nvi's "W" syntax,
// as for :map: a ^V quotes, and the replacement runs to the end of the
// argument, trailing blanks included (nvi ex_cmd.c "abbreviate").
//
// With no argument nvi lists the abbreviations, or says there are none
// (ex_abbrev.c ex_abbr); the listing itself is not done yet (D169). A word
// with no replacement is a usage error (ex.c "W" syntax: goto usage).
func (e *Engine) exAbbreviate(c *exCmd) error {
	lhs, rhs, ok := splitMapWords(c.arg)
	if !ok {
		if lhs != "" {
			return fmt.Errorf("Usage: %s", nviUsage["abbreviate"])
		}
		if len(e.scr.maps.abbrev) == 0 {
			e.scr.msg, e.scr.msgKind = "No abbreviations to display", MsgInfo
		}
		return nil
	}
	e.scr.maps.abbrev[lhs] = rhs
	return nil
}

// exUnabbreviate deletes an abbreviation. Its argument is one word (nvi's
// "w1r" syntax); deleting a word that is not an abbreviation is an error
// (M_ERR), so a script stops there (nvi ex_abbrev.c ex_unabbr) (D328).
func (e *Engine) exUnabbreviate(c *exCmd) error {
	words := splitExBlanks(c.arg)
	if len(words) != 1 {
		return fmt.Errorf("Usage: %s", nviUsage["unabbreviate"])
	}
	lhs := words[0]
	if _, ok := e.scr.maps.abbrev[lhs]; !ok {
		return errors.New(`"` + lhs + `" is not an abbreviation`)
	}
	delete(e.scr.maps.abbrev, lhs)
	return nil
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

// activeMapTable is the map table for the key being read: :map in command
// mode, :map! in text input -- insert, replace, and the : / ? ! prompt, which
// nvi reads with TXT_MAPINPUT (vi/v_txt.c v_tcmd), D162.
func (e *Engine) activeMapTable() map[string]string {
	switch e.scr.mode {
	case ModeCommand:
		return e.scr.maps.command
	case ModeInsert, ModeReplace, ModeExColon:
		return e.scr.maps.insert
	}
	return nil
}

// isFuncMapLHS reports whether a map's lhs is "#" and digits: nvi's
// function-key map (ex/ex_map.c, SEQ_FUNCMAP). It binds the terminal's
// function key of that number, not the characters, so seq_find never
// matches it against typed keys (D163).
func isFuncMapLHS(lhs string) bool {
	if len(lhs) < 2 || lhs[0] != '#' {
		return false
	}
	for _, c := range lhs[1:] {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// funcKeyMap returns the rhs of the #N map for function key ev, if the
// active table has one and the key is read mapped.
func (e *Engine) funcKeyMap(ev KeyEvent) (string, bool) {
	if ev.Key != KeyFunc || ev.Mods != 0 || e.mapSuppressed() {
		return "", false
	}
	rhs, ok := e.activeMapTable()[fmt.Sprintf("#%d", ev.FuncN)]
	return rhs, ok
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
		e.dispatchSpecial(ev)
		return
	}
	if len(e.mapPending) == 0 && len(e.activeMapTable()) == 0 && !e.termKeyStart(ev) {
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
	case ModeExColon:
		// ^V quotes the next key, and once the line starts "unmap!"
		// input maps are off for the rest of it (v_txt.c txt_unmap).
		return e.scr.cmdLiteralNext || e.scr.cmdMapOff
	}
	return false
}

// resolveMap consumes mapPending as nvi's v_event_get does (common/key.c):
// a map whose lhs is a prefix of the buffer is expanded at once -- the
// shortest one, as seq_find meets it first in its sorted list, so with maps
// "ab" and "abc" typing "ab" runs "ab" with no wait (D151); else while the
// buffer is a strict prefix of some lhs it waits (unless forced by a
// timeout); else it flushes the leading key to the editor and retries.
func (e *Engine) resolveMap(forced bool) {
	for len(e.mapPending) > 0 {
		table := e.activeMapTable()
		tk := e.termKeyTable()
		if len(table) == 0 && len(tk) == 0 {
			e.flushMapPending()
			return
		}
		if !e.mapSuppressed() {
			s := pendingString(e.mapPending)
			if lhs := prefixMap(table, s); lhs != "" {
				rhs := table[lhs]
				e.mapPending = append([]KeyEvent(nil), e.mapPending[len([]rune(lhs)):]...)
				e.replay(decodeKeys(rhs), true)
				forced = false
				continue
			}
			// A terminal key sequence whose bytes came apart is the
			// key it stands for (D373).
			if seq := prefixTermKey(tk, s); seq != "" {
				e.mapPending = append([]KeyEvent(nil), e.mapPending[len([]rune(seq)):]...)
				e.dispatchSpecial(tk[seq])
				forced = false
				continue
			}
			if (isStrictPrefixOfSome(table, s) || isStrictPrefixOfTermKey(tk, s)) && !forced {
				return // a partial match: wait for more input or a timeout
			}
		}
		first := e.mapPending[0]
		e.mapPending = e.mapPending[1:]
		e.dispatchTyped(first)
		forced = false
	}
}

// termKeyTable is the terminal key table where keys are read mapped: command
// mode and text input (see activeMapTable), nil elsewhere.
func (e *Engine) termKeyTable() map[string]KeyEvent {
	if len(e.termKeys) == 0 {
		return nil
	}
	switch e.scr.mode {
	case ModeCommand, ModeInsert, ModeReplace, ModeExColon:
		return e.termKeys
	}
	return nil
}

// termKeyStart reports whether ev may begin a terminal key sequence: an
// <escape> read where the terminal keys are matched.
func (e *Engine) termKeyStart(ev KeyEvent) bool {
	if r, ok := mapKeyRune(ev); !ok || r != 0x1b {
		return false
	}
	return len(e.termKeyTable()) > 0 && !e.mapSuppressed()
}

// prefixTermKey returns the terminal key sequence that is a prefix of s, or
// "".
func prefixTermKey(tk map[string]KeyEvent, s string) string {
	for seq := range tk {
		if strings.HasPrefix(s, seq) {
			return seq
		}
	}
	return ""
}

// isStrictPrefixOfTermKey reports whether s begins some longer terminal key
// sequence.
func isStrictPrefixOfTermKey(tk map[string]KeyEvent, s string) bool {
	for seq := range tk {
		if len(seq) > len(s) && strings.HasPrefix(seq, s) {
			return true
		}
	}
	return false
}

// dispatchSpecial dispatches a key that is no character -- a cursor or
// function key -- as handleKeyEvent does: a #N map of a function key, else
// the key itself.
func (e *Engine) dispatchSpecial(ev KeyEvent) {
	if rhs, ok := e.funcKeyMap(ev); ok {
		e.replay(decodeKeys(rhs), true)
		return
	}
	e.dispatchKey(ev)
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

// prefixMap returns the map lhs nvi's seq_find matches against the keys s,
// or "": the shortest lhs that is a prefix of s. Function-key maps (#N)
// never match typed keys.
func prefixMap(table map[string]string, s string) string {
	best := ""
	for lhs := range table {
		if len(lhs) <= len(s) && strings.HasPrefix(s, lhs) && (best == "" || len(lhs) < len(best)) && !isFuncMapLHS(lhs) {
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
	src := e.pushReplay(rs)
	defer e.popReplay()
	for src.i < len(rs) {
		i := src.i
		if e.atAbort || mapped && e.flushMapped {
			e.queuedKeys -= len(rs) - i
			break
		}
		e.queuedKeys--
		src.i++
		e.mappedNext = mapped && i+1 < len(rs) || i+1 == len(rs) && outer
		e.curMapped = mapped
		e.dispatchRune(rs[i])
		e.placeBetweenCommands()
	}
	e.mappedNext, e.curMapped = outer, outerCur
	if !outer {
		e.flushMapped = false // the next key is not a mapped one
	}
}

// placeBetweenCommands places the screen map after a vi command that ends
// with more replayed keys waiting. nvi's vi loop calls vs_refresh after every
// command; while keys wait vs_paint does not draw, but it still moves the
// map to the cursor (vs_paint sections 5-7, with SC_SCR_TOP or
// SC_SCR_CENTER after a file switch) and shifts a leftright screen. So the
// placement of ":e file" or ":tag" in a map is taken from the line the switch
// set, and a later motion moves from that screen (D508). The last command is
// placed by Input, as for a typed key.
func (e *Engine) placeBetweenCommands() {
	if e.queuedKeys == 0 || e.atAbort {
		return
	}
	s := e.scr
	if s.mode != ModeCommand || !e.vi.idle() || s.exInput != nil || s.subConfirm != nil ||
		s.marea != nil || s.rows <= 0 {
		return
	}
	s.clampCursor()
	s.scrollToCursor()
	// The vi loop refreshes after every command, including while more
	// keys of the map wait (vs_refresh with UPDATE_SCREEN off).
	e.viLoopRefresh()
}

// replayAtBuffer dispatches the keys of an @ buffer. nvi's v_at pushes them
// onto the input queue without CH_MAPPED, where maps apply to them as to
// typed keys (D280). A map lhs must lie within the buffer: its end resolves
// a pending prefix as a timeout would.
func (e *Engine) replayAtBuffer(rs []rune) { e.replayQueued(rs, false) }

// replayQueued dispatches rs as keys pushed onto nvi's input queue without
// CH_MAPPED: an @ buffer, or (abbrev) an abbreviation's expansion and the
// key that triggered it (CH_ABBREVIATED), which count toward the expansion
// limit (see abbrevCount).
func (e *Engine) replayQueued(rs []rune, abbrev bool) {
	outer, outerCur := e.mappedNext, e.curMapped
	e.queuedKeys += len(rs)
	src := e.pushReplay(rs)
	defer e.popReplay()
	for src.i < len(rs) {
		i := src.i
		if e.atAbort || abbrev && !e.abbrevCount() {
			e.queuedKeys -= len(rs) - i
			break
		}
		if table := e.activeMapTable(); len(table) > 0 && !e.mapSuppressed() {
			end := len(rs)
			if n := i + maxLHSLen(table); n < end {
				end = n
			}
			if lhs := prefixMap(table, string(rs[i:end])); lhs != "" {
				n := len([]rune(lhs))
				e.queuedKeys -= n
				src.i += n
				e.mappedNext = src.i == len(rs) && outer
				e.replay(decodeKeys(table[lhs]), true)
				continue
			}
		}
		e.queuedKeys--
		src.i++
		e.mappedNext = src.i == len(rs) && outer
		e.curMapped = false
		e.dispatchRune(rs[i])
		e.placeBetweenCommands()
	}
	e.mappedNext, e.curMapped = outer, outerCur
	if !outer {
		e.flushMapped = false
	}
}

// replaySrc is a run of queued keys being dispatched (replay,
// replayQueued); i is the next one. The runs nest: a map's expansion runs
// inside the @ buffer that typed its lhs.
type replaySrc struct {
	rs []rune
	i  int
}

func (e *Engine) pushReplay(rs []rune) *replaySrc {
	src := &replaySrc{rs: rs}
	e.replaySrcs = append(e.replaySrcs, src)
	return src
}

func (e *Engine) popReplay() { e.replaySrcs = e.replaySrcs[:len(e.replaySrcs)-1] }

// takeQueuedKey takes the next key the editor already has queued -- the
// rest of a map's expansion, an @ buffer, a paste -- as nvi's vs_wait takes
// the next key of its input queue, unmapped. It reports false when there is
// none, and the key must come from the terminal.
func (e *Engine) takeQueuedKey() (rune, bool) {
	for j := len(e.replaySrcs) - 1; j >= 0; j-- {
		if src := e.replaySrcs[j]; src.i < len(src.rs) {
			r := src.rs[src.i]
			src.i++
			e.queuedKeys--
			return r, true
		}
	}
	return 0, false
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
		e.berrBell()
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
		if len(lhs) > len(s) && strings.HasPrefix(lhs, s) && !isFuncMapLHS(lhs) {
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
	case r == 0 || r >= 0x1c && r < 0x20:
		// ^@ ^\ ^] ^^ ^_ : the key the terminal front end gives for the
		// typed control key ('@' '\\' ']' '^' '_' with Ctrl), so a map or
		// an @ buffer runs the same command as the typed key (D510).
		e.dispatchKey(KeyEvent{Rune: r + 0x40, Mods: ModCtrl})
	case r < 0x20:
		e.dispatchKey(KeyEvent{Rune: r + 0x60, Mods: ModCtrl}) // ^A (1) -> 'a'+Ctrl
	default:
		e.dispatchKey(KeyEvent{Rune: r})
	}
}

// --- abbreviations ---

// The state of nvi's abbreviation check (vi/v_txt.c abb).
const (
	abNotSet  int8 = iota // no abbreviation check in this input
	abInWord              // the last character entered was a word character
	abNotWord             // it was not
)

// abStart is the abbreviation state an input begins in: nvi starts it in a
// word (AB_INWORD) when abbreviations exist, so a word typed at the very
// start of the input is checked (D166).
func (e *Engine) abStart() int8 {
	if len(e.scr.maps.abbrev) == 0 {
		return abNotSet
	}
	return abInWord
}

// abNext is the abbreviation state after the character r is entered.
func abNext(state int8, r rune) int8 {
	switch {
	case state == abNotSet:
		return abNotSet
	case isWordRune(r):
		return abInWord
	}
	return abNotWord
}

// abResolve is the state after a line is resolved by <CR> or a wrapmargin
// break (v_txt.c LINE_RESOLVE).
func abResolve(state int8) int8 {
	if state == abNotSet {
		return abNotSet
	}
	return abNotWord
}

// maxAbbrevExpansion is nvi's MAX_ABBREVIATION_EXPANSION (vi/v_txt.c).
const maxAbbrevExpansion = 256

// abbrevWord returns the abbreviation for the "word" that ends at column col
// of line, if it is one, and where the word starts. It finds the word as
// nvi's txt_abbrev does, with its historic off-by-one: the type -- word or
// non-word -- of the character before the last one decides how far back the
// word goes, so ":ab -a foo" expands "-a" (D167). The word never reaches back
// past lo, where the input began on this line, or a blank: text typed before
// the input is not part of it (D166).
func (e *Engine) abbrevWord(line []rune, col, lo int) (start int, rhs string, ok bool) {
	if col <= lo || col > len(line) {
		return 0, "", false
	}
	blank := func(r rune) bool { return r == ' ' || r == '\t' }
	off := col - 1
	switch {
	case off == lo || blank(line[off-1]):
	case isWordRune(line[off-1]):
		for {
			off--
			if off == lo || !isWordRune(line[off-1]) {
				break
			}
		}
	default:
		for {
			off--
			if off == lo || isWordRune(line[off-1]) || blank(line[off-1]) {
				break
			}
		}
	}
	rhs, ok = e.scr.maps.abbrev[string(line[off:col])]
	return off, rhs, ok
}

// pushAbbrev feeds an abbreviation's expansion, then the key that triggered
// it (when trigger is set), back as input, as nvi's txt_abbrev pushes them
// onto the input queue (CH_ABBREVIATED): the expansion is entered like typed
// text, so R mode overwrites with it, wrapmargin breaks it, maps apply to it
// and an abbreviation in it expands in turn (D225, D167). An expansion that
// keeps expanding stops at nvi's limit (abbrevCount).
func (e *Engine) pushAbbrev(rhs string, trigger *KeyEvent) {
	rs := []rune(rhs)
	if trigger != nil {
		if r, ok := mapKeyRune(*trigger); ok {
			rs = append(rs, r)
			trigger = nil
		}
	}
	if e.abDepth == 0 {
		e.abCnt, e.abFlush = 0, false
	}
	e.abDepth++
	defer func() { e.abDepth-- }()
	e.replayQueued(rs, true)
	if trigger != nil && e.abbrevCount() {
		e.dispatchKey(*trigger) // an arrow key: no character to map
	}
}

// abbrevCount counts one key fed back by an abbreviation and reports
// whether it may be entered. Past nvi's limit of 256 keys in a row every
// key still queued by abbreviations is discarded, with nvi's message
// (v_txt.c, v_event_flush CH_ABBREVIATED).
func (e *Engine) abbrevCount() bool {
	if e.abFlush {
		return false
	}
	if e.abCnt++; e.abCnt > maxAbbrevExpansion {
		e.abFlush = true
		e.scr.msg, e.scr.msgKind = "Abbreviation exceeded expansion limit: characters discarded", MsgError
		return false
	}
	return true
}

// colonAbbrevKey is nvi's abbreviation check on the : / ? ! prompt
// (txt_abbrev with TXT_INFOLINE), before ev -- a non-word character, <CR>,
// <NL> or <Esc> -- is entered: if the word before the end of the line is an
// abbreviation, it is erased and the expansion and ev are fed back as
// input. It reports whether it took ev. As in nvi, a line that starts with
// an :ab or :unab command name expands nothing after it, so the commands
// can name an abbreviation (D168).
func (e *Engine) colonAbbrevKey(ev KeyEvent) bool {
	s := e.scr
	if s.cmdAbState != abInWord {
		return false
	}
	col := len(s.colon)
	start, rhs, ok := e.abbrevWord(s.colon, col, 0)
	if col == 0 {
		return false
	}
	if start == 0 {
		d, err := findCmd(string(s.colon[:col]))
		if s.cmdAbOff = err == nil && (d.full == "abbreviate" || d.full == "unabbreviate"); s.cmdAbOff {
			return false
		}
	} else if s.cmdAbOff {
		return false
	}
	if !ok {
		return false
	}
	s.colon = s.colon[:start]
	e.pushAbbrev(rhs, &ev)
	return true
}

// colonUnmapCheck is nvi's txt_unmap, run as a blank is entered on the
// prompt: when the line so far is a single word that names "unmap!", input
// maps are off for the rest of the line, so ":unmap! x" can name a mapped x
// (D162).
func (e *Engine) colonUnmapCheck() {
	s := e.scr
	if s.cmdMapOff || len(s.colon) < 2 {
		return
	}
	w := s.colon
	for _, r := range w {
		if r == ' ' || r == '\t' {
			return
		}
	}
	if w[len(w)-1] != '!' {
		return
	}
	if d, err := findCmd(string(w[:len(w)-1])); err == nil && d.full == "unmap" {
		s.cmdMapOff = true
	}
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

// Render rings a scheduled bell before the screen is drawn (nvi vs_resolve
// rings G_BELLSCHED ahead of the refresh).
func (b bellCounter) Render(v View, cs ChangeSet) {
	b.e.ringScheduledBell()
	b.Frontend.Render(v, cs)
}

// berrBell is the bell of an nvi M_BERR message (common/msg.c msgq sets
// G_BELLSCHED): it is counted at once, so the vi loop sees the command
// failed, but rung only at the next resolve -- the end of a command with no
// mapped keys waiting, or the next screen update -- so the M_BERR bells of
// a map ring once: a failed motion and the "mapped keys discarded" that
// follows it give one bell, as in nvi (D509). Bells nvi rings directly
// (scr_bell) still use fe.Bell.
func (e *Engine) berrBell() {
	e.bells++
	e.bellSched = true
}

// ringScheduledBell rings a bell scheduled by berrBell (nvi vs_resolve).
func (e *Engine) ringScheduledBell() {
	if e.bellSched {
		e.bellSched = false
		e.host.Bell()
	}
}
