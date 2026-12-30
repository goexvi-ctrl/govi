package engine

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Maps and abbreviations (nvi's seq machinery, common/seq.c, ex/ex_map.c).
//
// A map replaces a typed key sequence with another in command mode (:map) or
// insert mode (:map!). An abbreviation replaces a just-typed word in insert
// mode (:abbreviate). Map expansion happens in the engine's input path, ahead
// of the vi state machine. With the remap option (on by default) the keys of
// a map's right-hand side are mapped again as they are read, as nvi's
// v_event_get does (see remapKey); with noremap they are sent literally.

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
	table := e.scr.maps.command
	if c.force {
		table = e.scr.maps.insert
	}
	if !ok {
		if lhs != "" {
			// A word with no replacement (nvi ex.c syntax "W": goto usage).
			return fmt.Errorf("Usage: %s", nviUsage["map"])
		}
		// No argument: list the maps (nvi ex_map.c, seq_dump).
		if lines := mapListing(table); len(lines) > 0 {
			e.showOutput(lines)
		} else if c.force {
			e.scr.msg, e.scr.msgKind = "No input map entries", MsgInfo
		} else {
			e.scr.msg, e.scr.msgKind = "No command map entries", MsgInfo
		}
		return nil
	}
	// The characters are taken as they are: "^A" typed as two characters is
	// those two, and a control key comes after a ^V (D549).
	key := []rune(lhs)
	// Some single keys may not be remapped in command mode: <colon>,
	// <escape> and <newline> (nvi ex_map.c, K_COLON K_ESCAPE K_NL). A
	// function-key map (#N) is not checked.
	if !c.force && len(key) == 1 {
		switch key[0] {
		case ':', 0x1b, '\n':
			return fmt.Errorf("The %s character may not be remapped", keyDisplay(key[0]))
		}
	}
	table[lhs] = rhs
	return nil
}

// mapListing is nvi's seq_dump of a map or abbreviation table (common/seq.c):
// one line per entry, sorted by the left side (nvi keeps its list sorted,
// seq_set), the left side and then the right side with each character as
// nvi's KEY_NAME shows it (^X for a control character), the right side
// starting at the next multiple of six columns (STANDARD_TAB). A function-key
// map is listed as it was typed, "#1    dd"; nvi lists the string the terminal
// sends for the key, with "function key 1" after it. nvi's list also has its
// maps of the cursor and editing keys, which are not maps in govi (D551).
func mapListing(table map[string]string) []string {
	keys := make([]string, 0, len(table))
	for lhs := range table {
		keys = append(keys, lhs)
	}
	sort.Strings(keys)
	lines := make([]string, 0, len(keys))
	for _, lhs := range keys {
		var b strings.Builder
		n := 0
		for _, r := range lhs {
			nm := KeyName(r)
			b.WriteString(nm)
			n += len([]rune(nm))
		}
		for pad := mapListTab - n%mapListTab; pad > 0; pad-- {
			b.WriteByte(' ')
		}
		for _, r := range table[lhs] {
			b.WriteString(KeyName(r))
		}
		lines = append(lines, b.String())
	}
	return lines
}

// mapListTab is nvi's STANDARD_TAB (common/key.h), the column step of a map
// listing.
const mapListTab = 6

// exUnmap deletes a map. Its argument is one word (nvi syntax "!w1r",
// argv_exp3: a ^V quotes the next character); no word or more than one is
// a usage error.
func (e *Engine) exUnmap(c *exCmd) error {
	words := splitQuotedWords(c.arg)
	if len(words) != 1 {
		return fmt.Errorf("Usage: %s", nviUsage["unmap"])
	}
	lhs := words[0]
	m := e.scr.maps.command
	if c.force {
		m = e.scr.maps.insert
	}
	if _, ok := m[lhs]; !ok {
		// nvi ex_unmap: an M_INFO message, and the command fails, so a
		// script stops there (silently) (D321).
		return e.infoFail(`"` + lhs + `" isn't currently mapped`)
	}
	delete(m, lhs)
	return nil
}

// splitQuotedWords splits arg into blank-separated words as nvi's argv_exp3
// does: a ^V quotes the next character, a blank included, and is dropped.
func splitQuotedWords(arg string) []string {
	r := []rune(arg)
	var words []string
	for i := 0; i < len(r); {
		for i < len(r) && (r[i] == ' ' || r[i] == '\t') {
			i++
		}
		if i == len(r) {
			break
		}
		var w []rune
		for ; i < len(r) && r[i] != ' ' && r[i] != '\t'; i++ {
			if r[i] == 0x16 && i+1 < len(r) {
				i++
			}
			w = append(w, r[i])
		}
		words = append(words, string(w))
	}
	return words
}

// exAbbreviate defines an abbreviation. Its argument is nvi's "W" syntax,
// as for :map: a ^V quotes, and the replacement runs to the end of the
// argument, trailing blanks included (nvi ex_cmd.c "abbreviate"), so
// ":ab a b c d" makes "a" stand for "b c d".
//
// With no argument it lists the abbreviations, or says there are none (nvi
// ex_abbrev.c ex_abbr, D169). A word with no replacement is a usage error
// (ex.c "W" syntax: goto usage). The word must end with a word character,
// contain no blank, and not mix word and non-word characters except at its
// last character, nvi's checks for a word txt_abbrev can find.
func (e *Engine) exAbbreviate(c *exCmd) error {
	lhs, rhs, ok := splitMapWords(c.arg)
	if !ok {
		if lhs != "" {
			return fmt.Errorf("Usage: %s", nviUsage["abbreviate"])
		}
		if lines := mapListing(e.scr.maps.abbrev); len(lines) > 0 {
			e.showOutput(lines)
		} else {
			e.scr.msg, e.scr.msgKind = "No abbreviations to display", MsgInfo
		}
		return nil
	}
	w := []rune(lhs)
	if !isWordRune(w[len(w)-1]) {
		return errors.New(`Abbreviations must end with a "word" character`)
	}
	if strings.ContainsAny(lhs, " \t") {
		return errors.New("Abbreviations may not contain tabs or spaces")
	}
	for i := 0; i+2 < len(w); i++ {
		if isWordRune(w[i]) != isWordRune(w[i+1]) {
			return errors.New("Abbreviations may not mix word/non-word characters, except at the end")
		}
	}
	e.scr.maps.abbrev[lhs] = rhs
	return nil
}

// exUnabbreviate deletes an abbreviation. Its argument is one word (nvi's
// "w1r" syntax); deleting a word that is not an abbreviation is an error
// (M_ERR), so a script stops there (nvi ex_abbrev.c ex_unabbr) (D328).
func (e *Engine) exUnabbreviate(c *exCmd) error {
	words := e.exWords(c.arg)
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
// quoted control character fires (D161). A key with no character (an arrow, a
// function key) is matched by the string a terminal sends for it (keyMap);
// else it flushes any partial map and is dispatched directly.
func (e *Engine) handleKeyEvent(ev KeyEvent) {
	if _, ok := mapKeyRune(ev); !ok {
		if lhs, rhs, ok := e.keyMap(ev); ok {
			e.mapPending = nil
			e.expandMap(lhs, rhs)
			return
		}
		e.flushMapPending()
		cmd, ok := e.mappedCommand(ev)
		if !ok {
			e.dispatchSpecial(ev)
			return
		}
		ev = cmd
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
				e.mapPending = append([]KeyEvent(nil), e.mapPending[len([]rune(lhs)):]...)
				e.expandMap(lhs, table[lhs])
				forced = false
				continue
			}
			// A terminal key sequence whose bytes came apart is the
			// key it stands for (D373).
			if seq := prefixTermKey(tk, s); seq != "" {
				e.mapPending = append([]KeyEvent(nil), e.mapPending[len([]rune(seq)):]...)
				if cmd, ok := e.mappedCommand(tk[seq]); ok {
					e.mapPending = append([]KeyEvent{cmd}, e.mapPending...)
				} else {
					e.dispatchSpecial(tk[seq])
				}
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
		e.placeBetweenCommands()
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
// function key -- as handleKeyEvent does: a map of the key, else the key
// itself.
func (e *Engine) dispatchSpecial(ev KeyEvent) {
	if lhs, rhs, ok := e.keyMap(ev); ok {
		e.expandMap(lhs, rhs)
		return
	}
	if rhs, ok := e.funcKeyMap(ev); ok {
		e.replay([]rune(rhs), true)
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
		e.placeBetweenCommands()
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
// mapped replay (flushMapped, D254). With the remap option the keys of a
// mapped replay are mapped again as they are read (remapKey, D159), and the
// string of a terminal key is that key (queuedKeyString, D517).
func (e *Engine) replay(rs []rune, mapped bool) { e.replayFrom(rs, mapped, 0) }

// expandMap runs rhs, the right-hand side of the map whose lhs was just
// read, as a mapped replay. When rhs begins with lhs those first keys are
// not mapped again (nvi v_event_get init_nomap, CH_NOMAP), so "map! { {^M"
// does not loop.
func (e *Engine) expandMap(lhs, rhs string) {
	rs := []rune(rhs)
	e.replayFrom(rs, true, initNoMap([]rune(lhs), rs))
}

// initNoMap is how many keys at the start of rhs are not mapped again: the
// length of lhs when rhs begins with it, else 0.
func initNoMap(lhs, rhs []rune) int {
	if len(rhs) < len(lhs) || string(rhs[:len(lhs)]) != string(lhs) {
		return 0
	}
	return len(lhs)
}

// replayFrom is replay with the first nomap keys of rs not mapped again.
func (e *Engine) replayFrom(rs []rune, mapped bool, nomap int) {
	outer, outerCur := e.mappedNext, e.curMapped
	e.queuedKeys += len(rs)
	src := e.pushReplay(rs)
	src.nomapEnd = nomap
	defer e.popReplay()
	remap := mapped && e.scr.opts.Bool("remap")
	for src.i < len(src.rs) {
		if e.atAbort || mapped && e.flushMapped {
			e.queuedKeys -= len(src.rs) - src.i
			break
		}
		var key SpecialKey // the terminal key the next ones are, if any
		n := 1
		if remap && src.i >= src.nomapEnd {
			if e.remapKey(src, outer) {
				continue
			}
			if seq, k, ok := e.queuedKeyString(src.rs[src.i:]); ok {
				if n = len([]rune(seq)); e.scr.mode == ModeCommand {
					// Its command takes its place, and is mapped in turn.
					cmd := []rune(keyCommands[k])
					e.queuedKeys += len(cmd) - n
					src.splice(n, cmd)
					continue
				}
				key = k
			}
		}
		r := src.rs[src.i]
		e.queuedKeys -= n
		src.i += n
		e.mappedNext = mapped && src.i < len(src.rs) || src.i == len(src.rs) && outer
		e.curMapped = mapped
		if key != KeyNone {
			e.dispatchKey(KeyEvent{Key: key})
		} else {
			e.dispatchRune(r)
		}
		if mapped && e.flushMapped {
			// The command failed and the rest of the map is gone before
			// the screen is refreshed for it, so nothing mapped waits
			// then (the message goes at the next key, D614).
			e.queuedKeys -= len(src.rs) - src.i
			src.i = len(src.rs)
			e.mappedNext = false
		}
		e.placeBetweenCommands()
	}
	e.mappedNext, e.curMapped = outer, outerCur
	if !outer {
		e.flushMapped = false // the next key is not a mapped one
	}
}

// remapKey maps the next key of src, a map's expansion, again, as nvi's
// v_event_get does with remap set (common/key.c): when the keys from there
// begin with a map's lhs, the lhs is taken off and the map's rhs put in its
// place, to be read in turn, so "map X Y" and "map Y dd" make X delete a
// line. The keys are read in the mode they arrive in -- :map in command
// mode, :map! in text input -- and not where a key is read unmapped
// (mapSuppressed). When the rhs begins with the lhs, those first keys are
// not mapped again ("map n nz." and "map! { {^M" do not loop). A lhs must
// end within src; outer tells whether the keys after src are mapped ones.
//
// A map that keeps expanding ("map X Y" with "map Y X", "map x xx") runs
// until a command fails or the user interrupts it: nvi has no limit, and
// checks for an interrupt as it expands. It reports whether it took the
// key.
func (e *Engine) remapKey(src *replaySrc, outer bool) bool {
	if e.mapSuppressed() {
		return false
	}
	table := e.activeMapTable()
	if len(table) == 0 {
		return false
	}
	end := min(len(src.rs), src.i+maxLHSLen(table))
	lhs := prefixMap(table, string(src.rs[src.i:end]))
	if lhs == "" {
		return false
	}
	n := len([]rune(lhs))
	if e.Interrupted() {
		// nvi returns E_INTERRUPT with the lhs taken off the queue, and
		// the vi loop throws the mapped keys still queued away (vi.c
		// gc_err_noflush, v_event_flush CH_MAPPED).
		msg := "Interrupted"
		if src.i+n < len(src.rs) || outer {
			msg = "Interrupted: mapped keys discarded"
		}
		e.scr.msg, e.scr.msgKind = msg, MsgError
		e.intrEcho = msg
		e.flushMapped = true
		return true
	}
	rhs := []rune(table[lhs])
	e.queuedKeys += len(rhs) - n
	src.splice(n, rhs)
	src.nomapEnd = src.i + initNoMap([]rune(lhs), rhs)
	return true
}

// placeBetweenCommands places the screen map after a vi command that ends
// with more keys waiting: replayed ones, or typed ones held for a map or a
// terminal key ("20G10oxx<Esc>H" read at once holds the <Esc> until the H,
// which must see the screen the insert left; D586). nvi's vi loop calls
// vs_refresh after every command; while keys wait vs_paint does not draw, but
// it still moves the map to the cursor (vs_paint sections 5-7, with
// SC_SCR_TOP or SC_SCR_CENTER after a file switch) and shifts a leftright
// screen. So the placement of ":e file" or ":tag" in a map is taken from the
// line the switch set, and a later motion moves from that screen (D508). The
// last command is placed by Input, as for a typed key.
func (e *Engine) placeBetweenCommands() {
	if !e.keysWaiting() || e.atAbort {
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
				e.expandMap(lhs, table[lhs])
				continue
			}
		}
		if seq, k, ok := e.queuedKeyString(rs[i:]); ok {
			n := len([]rune(seq))
			e.queuedKeys -= n
			src.i += n
			e.mappedNext = src.i == len(rs) && outer
			if e.scr.mode == ModeCommand {
				e.expandMap(seq, keyCommands[k])
				continue
			}
			e.curMapped = true
			e.dispatchKey(KeyEvent{Key: k})
			e.placeBetweenCommands()
			continue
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
	// The keys before nomapEnd are not mapped again: the start of a
	// map's rhs that repeats its lhs (nvi CH_NOMAP, remapKey).
	nomapEnd int
}

// intrMsg is the message of a ^C key: "Interrupted", or the message of the
// interrupt that stopped a map's expansion just before when the key is that
// interrupt's ^C (intrEcho).
func (e *Engine) intrMsg() string {
	msg := "Interrupted"
	if e.intrEcho != "" {
		msg, e.intrEcho = e.intrEcho, ""
	}
	return msg
}

// splice replaces the n keys at src.i with rs, as nvi's v_event_push puts
// a map's rhs at the head of its input queue in place of the lhs. Room
// freed by the keys already read is used first; otherwise the keys move
// to a new slice with room in front, so a map that keeps growing its input
// ("map! a aaaa") costs no more than the keys it reads.
func (src *replaySrc) splice(n int, rs []rune) {
	at := src.i + n
	if len(rs) <= at {
		src.i = at - len(rs)
		copy(src.rs[src.i:], rs)
		return
	}
	rest := src.rs[at:]
	room := max(64, len(rest)+len(rs))
	nrs := make([]rune, room+len(rs)+len(rest))
	copy(nrs[room:], rs)
	copy(nrs[room+len(rs):], rest)
	src.rs, src.i = nrs, room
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
	case s.msg != "" && len(e.mapMsgs) > 0:
		e.queueMsg() // endMapMsgs joins them
		s.msg, s.msgKind = msg, MsgError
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

// mapOver reports whether no key of a map follows the command that has just
// run: none was queued, or it failed and they were thrown away.
func (e *Engine) mapOver() bool { return !e.mappedNext || e.flushMapped }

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
		e.vi.insMsg = e.scr.msg // it goes at the next key (D537)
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
	b.e.ringHost()
}

// ringHost rings the bell, or flashes the screen with the flash option, which
// ex mode does not look at (nvi cl/cl_funcs.c cl_bell).
func (e *Engine) ringHost() {
	if f, ok := e.host.(Flasher); ok && e.scr != nil && e.scr.opts.Bool("flash") && !e.onExScreen() {
		f.Flash()
		return
	}
	e.host.Bell()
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
		e.ringHost()
	}
}
