package engine

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"govi/engine/mark"
	"govi/engine/register"
	"govi/engine/undo"
)

// vimode is the vi command/insert state machine. It corresponds to nvi's vi
// command loop and the vikeys dispatch table (vi/vi.c, vi/v_cmd.c), accumulating
// counts, register selection, and operator+motion commands across keystrokes,
// and driving insert mode. It lives in the engine package (rather than a
// subpackage) because it is intrinsically coupled to the per-view screen state;
// the embedding boundary that matters for GUIs is Frontend/View, which stays
// independent of this.
type vimode struct {
	// command-building state
	count     int
	haveCount bool
	// countOver is set when the count being typed no longer fits: the
	// digits are read to the end and the command is then refused (D030).
	countOver bool
	reg       rune // selected register (0 = none)
	awaitReg  bool // saw '"', next key is the register name
	regQuote  bool // a ^V after the '"': the next key is the name, quoted
	regLate   bool // reg was given after a count ("3"a"), so the command key is next
	op        rune // pending operator (0 = none)
	opCount   int
	opReg     rune
	cutReq    bool // the operator's motion is an nvi VM_CUTREQ one (motion.cutReq)
	pending   rune // command awaiting a single char (f F t T r m ` ')

	// search-as-motion: a / or ? typed while an operator is pending defers the
	// operator until the search line completes (d/pat, y/pat). searchOp holds the
	// operator (0 = a plain search, just move the cursor); searchStart is the
	// cursor at the time, the start of the operated range.
	searchOp      rune
	searchOpReg   rune
	searchOpCount int
	searchStart   Pos

	// z command: [line]z[window][type] (nvi v_z.c).
	zLine       int64 // count1 line (0 = current line)
	zCount2     int   // digits after z
	zCount2Set  bool  // saw at least one digit after z
	zCount2Over bool  // the digits after z do not fit (D030)

	// f/t repeat state for ; and ,
	findCmd  rune
	findChar rune

	// cursor-column maintenance: preserveCol means this command keeps the
	// desired display column (j, k, m, ^G, a command that was never read to
	// its end: see keepColumn); setEOL means it makes the column sticky to
	// the end of line ($).
	preserveCol bool
	setEOL      bool

	// insert/replace mode
	inserting   bool
	replaceMode bool
	insertText  []rune // text typed this insert (for dot)
	insertEnter Pos    // where insert began (bounds ^U)
	overtyped   []rune // R-mode: original chars overtyped this insert (noOrig = appended past EOL), for backspace restore
	insertCmd   rune   // command that entered insert (i/a/o/O/c/R...)
	insertCount int    // repeat count for the insertion
	literalNext bool   // ^V was typed; insert the next key literally
	// insMsg is a message text input showed (showmatch's "Unmatched )"):
	// the next key erases it, as nvi's refresh does (D371).
	insMsg  string
	hexMode bool   // ^X was typed; collecting hex digits
	hexBuf  []rune // accumulated hex digits
	// savedKeys are the keys of the last text input, which ^@ typed first
	// in an insert replays (nvi vip->rep, kept by TXT_RECORD).
	savedKeys []KeyEvent

	// bsQuote is set just after a '\' is typed: an erase or kill key next
	// replaces it with that control character (nvi v_txt.c K_BACKSLASH,
	// Q_BTHIS). wmSkip is set when a typed <blank> made wrapmargin break
	// the line: a <space> typed next is discarded (nvi wm_skip).
	bsQuote bool
	wmSkip  bool

	// A pending ^V or ^X is shown in the line as nvi shows it: phLen
	// placeholder runes ("^", or ^X and the hex digits so far) at column
	// phCol; in R mode they cover the characters in phSaved, which come
	// back when the placeholder goes (see phShow).
	phCol   int
	phLen   int
	phSaved []rune

	// rQuote is set when r's character began with ^V: the next key is the
	// character, taken literally (nvi v_replace.c quote).
	rQuote bool
	// charQuote is set when the character of f F t T m ` ' [ ] Z z # began
	// with ^V (nvi vi/vi.c v_key EC_QUOTED): an interrupt key is then a
	// character.
	charQuote bool
	// cmdQuote is set by a ^V (or ^Q) read for a command key, a count digit
	// or a motion key: nvi's v_key skips it and quotes the next key (vi/vi.c
	// K_VLNEXT), which then runs as it would have. cmdQuoteIdle records that
	// no command was in progress before the ^V, so the key after it still
	// starts the command (a lone <escape> is "Already in command mode").
	cmdQuote, cmdQuoteIdle bool

	// insBreaks records each line break made during this insert (<CR>, or a
	// wrapmargin break), newest last: nvi's queue of TEXT lines, which lets
	// <BS>, ^W and ^U at column 0 back up onto the previous line (txt_backup).
	insBreaks []insBreak

	// insKeys are the keys typed during this insert, which a count repeats
	// by running them again (nvi v_txt.c records them in vip->rep and
	// replays them for rcount, TXT_REPLAY). insReplay is set while that
	// repeat runs: nothing is recorded, abbreviations are off and the erase
	// keys do not ring the bell.
	insKeys   []KeyEvent
	pasting   bool // insertPaste is putting pasted text in
	insReplay bool

	// abState is the abbreviation state of this insert (nvi abb, see
	// abNext). abSkipRecord is set when the key just handled triggered an
	// abbreviation: it was fed back after the expansion and recorded
	// there, so the deferred recordInsKey skips it.
	abState      int8
	abSkipRecord bool

	// autoindent state for insert-mode ^D (nvi v_txt.c tp->ai / carat / nochange).
	// aiCount is the count of leading autoindent whitespace runes on the current
	// line; ^D only erases within it, past it ^D is a literal control character.
	// aiCarat records a just-typed '^' or '0' so the next ^D takes the ^^D / 0^D
	// form. aiRestore holds the indent ^^D erased, to reinstate on the next
	// autoindented line.
	aiCount   int
	aiCarat   rune
	aiRestore []rune
	// aiAbove holds the aiCount of each line this insertion opened with <CR>
	// above the cursor line, oldest first (nvi keeps tp->ai per TEXT in the
	// input chain). <Esc> resolves them all (nvi txt_ai_resolve).
	aiAbove []int

	// dot repeat (the dot command itself is per screen: screen.dot)
	rec []KeyEvent
	// recMapped is set when a key of the command being recorded came from
	// a map: nvi does not make such a command the dot command (vi/vi.c
	// "commands which used mapped keys did not set the dot command"), D277.
	recMapped bool
	// cmdMapped is set when the current command's first key came from a
	// map: nvi's vi loop did not log the cursor before it, so its changes
	// join the map's undo event (beginChange, D283).
	cmdMapped bool
	// subst marks the c operator run for s (see logCorrect), xchar the d
	// operator run for x.
	subst bool
	xchar bool
	// cmdBells is the engine's bell count when the current command began,
	// and atErr records an @ command that failed before running its
	// buffer: what tells the vi loop a command failed (D254).
	cmdBells int
	// cmdErr marks the current command as failed when it rings no bell
	// and leaves no error message (z or Z with an unknown key).
	cmdErr bool
	// cmdRan marks a filter that ran without a prompt (!n, or '.' of a !):
	// the command worked, though its utility may have left an error message
	// (nvi ex_bang: "The ! commands never return an error").
	cmdRan    bool
	atErr     bool
	replaying bool
	changed   bool // current command modified the buffer
	// yanked marks a command that sets dot without changing the buffer: nvi
	// gives y (and Y) V_DOT in vi/v_cmd.c, so "yy" then "." yanks again.
	yanked bool

	// numbered-register put ring: putReg is the register the current command's
	// put drew from (0 = none); see screen.dotPutReg.
	putReg rune

	// lingerScr is the screen whose message line keeps an earlier message
	// while the current command is typed (see linger).
	lingerScr *screen
}

// newVimode initializes the machine.
func newVimode() *vimode { return &vimode{} }

func effCount(c int) int {
	if c <= 0 {
		return 1
	}
	return c
}

func (m *vimode) idle() bool {
	return !m.haveCount && m.op == 0 && m.reg == 0 && !m.awaitReg && m.pending == 0 && !m.inserting && !m.cmdQuote
}

// pendingStateExceptQuote is pendingState without a pending ^V.
func (m *vimode) pendingStateExceptQuote() bool {
	return m.haveCount || m.op != 0 || m.reg != 0 || m.awaitReg || m.pending != 0 || m.inserting
}

func (m *vimode) pendingState() bool {
	return m.haveCount || m.op != 0 || m.reg != 0 || m.awaitReg || m.pending != 0 || m.inserting || m.cmdQuote
}

// key is the entry point for every keystroke while not on the colon line.
func (m *vimode) key(e *Engine, ev KeyEvent) {
	// A key arriving with no command in progress starts a new command: count
	// it (nvi vi/vi.c:226 ++sp->ccnt; see moreFilesCheck). A '.' replay is
	// part of the '.' command, already counted; a lone <escape> is no command
	// (nvi v_cmd returns before the count).
	if m.idle() && !m.replaying && ev.Key != KeyEscape {
		e.scr.ccnt++
	}
	// A command other than ':' (a lone <escape> too) ends what a -t start
	// left of nvi's SC_FSWITCH (vi/vi.c clears it after each pass of its
	// loop); a colon command clears it when it is done (runColon), and one
	// that was given up is done by the next ':'.
	if e.startSwitch && m.idle() && !m.replaying {
		if ev.Rune != ':' || ev.Key != KeyNone || e.startSwitchColon {
			e.startSwitch = false
		}
		e.startSwitchColon = true
	}
	start := m.idle()
	quotedStart := m.cmdQuote && m.cmdQuoteIdle && !m.pendingStateExceptQuote()
	wasInserting := m.inserting
	atName, rChar := m.pending == '@', m.pending == 'r'
	if start && !m.replaying {
		m.linger(e.scr)
	}
	if !m.replaying {
		if !m.inserting && m.pending == 0 && !m.awaitReg && m.idle() {
			m.rec = m.rec[:0]
			m.recMapped = false
			m.cmdMapped = e.curMapped
			if !e.curMapped {
				// nvi's vi loop logs the cursor before a command that
				// is not part of a map (vi/vi.c log_cursor).
				e.scr.log.Anchor(undo.Pos{Line: e.scr.cursor.Line, Col: e.scr.cursor.Col})
			}
			m.cmdBells = e.bells
			m.cmdErr = false
			m.cmdRan = false
			m.atErr = false
			e.logCorrectSet = false
		}
		m.rec = append(m.rec, ev)
		// Keys read by text input do not count (nvi's v_txt does not set
		// v_cmd's mapped flag).
		if !m.inserting && e.curMapped {
			m.recMapped = true
		}
	}

	switch {
	case m.inserting:
		m.insertKey(e, ev)
	case m.awaitReg:
		m.bufferName(e, ev)
	case m.pending != 0:
		m.charArg(e, ev)
	default:
		m.commandKey(e, ev)
	}

	if (!m.pendingState() || m.inserting) && m.lingerScr != nil {
		// The screen the command began on: ^W may have left it.
		m.lingerScr.linger, m.lingerScr.lingerInv = "", nil
		m.lingerScr = nil
	}
	if !m.pendingState() {
		failed := !m.replaying && !wasInserting && m.cmdFailed(e, ev, start || quotedStart, atName, rChar)
		m.finishCommand(e)
		if failed {
			e.viCommandFailed()
		}
		// nvi's vi loop logs the cursor after each command that is not
		// followed by more keys of a map (vi/vi.c log_cursor): the redo
		// cursor of a change the command made.
		if e.mapOver() {
			// nvi vs_resolve: the M_BERR bells of the command (D509).
			e.ringScheduledBell()
			e.settleUndo()
			// The report option (nvi vs_resolve, at the top of the vi
			// loop: not between the commands of a map).
			e.viReport()
		}
		m.cmdMapped = false // changes made outside a vi command do not join
		e.noteViCommand()
	}
}

// linger keeps the message line as it is when a vi command begins: nvi
// repaints that line only when a command ends (vi/vi.c: vs_resolve, then
// vs_refresh, which leaves the mode line alone while a message is up), so a
// message stays while the next command is still being typed. "3'z" keeps
// "Usage: '['a-z]" up while z waits for its character (D379); it goes when
// the command ends or text input begins. Only the display keeps it: s.msg,
// which cmdFailed and the message code read, is cleared as before.
func (m *vimode) linger(s *screen) {
	s.linger, s.lingerInv = "", nil
	if s.msg == "" || s.mode != ModeCommand || s.marea != nil {
		return
	}
	m.lingerScr = s
	v := view{s: s}
	s.linger, s.lingerKind = v.Message()
	s.lingerInv = v.MessageInverse()
}

// bufferName takes the key after '"' (nvi vi/vi.c v_cmd, KEY(vp->buffer)).
func (m *vimode) bufferName(e *Engine, ev KeyEvent) {
	name, more := m.bufferNameKey(e, ev)
	if more {
		return
	}
	m.awaitReg = false
	if name != 0 {
		m.reg = name
		m.regLate = m.haveCount
	}
}

// bufferNameKey reads the key that names a buffer, after '"' or @: any
// character names one, a control character, a blank or '"' too (nvi
// vi/vi.c KEY: whatever v_key returns). As for every key of a vi command
// (v_key), ^V quotes the next key: more reports that one. nvi's quoting only
// keeps the next key from being an interrupt (cl_read turns ISIG off for
// it); the key keeps its meaning, so a quoted ^V quotes again and ^V is
// never a name. <escape>, quoted or not, cancels the command (KEY's
// K_ESCAPE test), and so does an unquoted interrupt (v_key E_INTERRUPT);
// name is then 0. A NUL names the buffer register.NulName.
func (m *vimode) bufferNameKey(e *Engine, ev KeyEvent) (name rune, more bool) {
	quoted := m.regQuote
	m.regQuote = false
	if isLiteralNextKey(ev) {
		m.regQuote = true
		return 0, true
	}
	if ev.Key == KeyEscape || ev.Rune == 0x1b || !quoted && colonInterrupt(ev) {
		if ev.Key != KeyEscape && ev.Rune != 0x1b {
			e.scr.msg, e.scr.msgKind = "Interrupted", MsgError
		}
		m.refuseKeys()
		m.reg = 0
		m.count, m.haveCount = 0, false
		m.op, m.opCount, m.opReg = 0, 0, 0
		return 0, false
	}
	r, ok := literalRune(ev)
	switch {
	case !ok:
		return 0, false
	case r == 0:
		return register.NulName, false
	}
	return r, false
}

// cmdFailed reports whether the vi command that ev completed failed, as nvi's
// vi loop sees it (vi/vi.c goto err): it rang the bell or left an error
// message, or <escape> cancelled it (v_cmd's esc: label returns GC_ERR,
// except for a lone <escape>, GC_ERR_NOFLUSH, and r<escape>, which
// v_replace accepts). An @ command fails only when it cannot run its buffer;
// what the buffer's own commands do is theirs.
func (m *vimode) cmdFailed(e *Engine, ev KeyEvent, start, atName, rChar bool) bool {
	if ev.Key == KeyEscape {
		return !start && !rChar
	}
	if atName {
		return m.atErr
	}
	if m.cmdRan {
		return false
	}
	s := e.scr
	return m.cmdErr || e.bells != m.cmdBells || s.msgKind == MsgError && s.msg != "" && s.msg != searchWrappedMsg
}

// finishCommand records the dot command when a buffer-changing command fully
// completes, and clears transient state.
func (m *vimode) finishCommand(e *Engine) {
	// Maintain the desired display column for vertical motions: j, k and the
	// commands without a VM_RCM_SET flag preserve it (keepColumn); $ only sets the end-of-line flag and keeps the old column
	// (nvi VM_RCM_SETLAST does not update sp->rcm), which ^E and ^Y still use;
	// every other command resets it to the cursor's column.
	if m.preserveCol || m.setEOL {
		if m.setEOL {
			e.scr.desiredEOL = true
		}
	} else {
		e.scr.setRCM()
		e.scr.desiredEOL = false
	}
	m.preserveCol = false
	m.setEOL = false

	if m.changed || m.yanked {
		if !m.replaying && !m.recMapped && len(m.rec) > 0 {
			e.scr.dot = append(e.scr.dot[:0], m.rec...)
			// Remember whether this dot command is a numbered-register put, so
			// a following '.' walks the delete ring rather than repeating "1.
			if m.putReg >= '1' && m.putReg <= '9' {
				e.scr.dotPutReg = m.putReg
			} else {
				e.scr.dotPutReg = 0
			}
		}
		// Undo direction (exf.undone) is reset in endChange only when a line
		// was actually mutated (nvi common/log.c log_line clears F_UNDO), so a
		// dot-recording command that changed no line (e.g. << on an unindented
		// line, >> on an empty line, ~ on digits) leaves the direction alone.
	}
	m.changed = false
	m.yanked = false
	m.count = 0
	m.haveCount = false
	m.countOver = false
	e.logCorrectSet = false
	m.reg = 0
	m.op = 0
	m.opCount = 0
	m.opReg = 0
	m.putReg = 0
}

// keepColumn makes the command that is ending leave the column j and k go
// back to alone. nvi's vi loop sets that column (sp->rcm) after a command
// whose VM_RCM_SET, SETFNB or SETNNB flag is up, whether or not its function
// succeeded: fz with no z resets it. It keeps it after
//   - a command whose vikeys[] entry has none of the flags: m ^E ^G ^L ^R ^W
//     ^Y Z, and ^^ before it gets to a file;
//   - keys v_cmd refused, before it copied the flags (refuseKeys);
//   - an operator whose motion failed: v_motion has cleared the flags (D069).
func (m *vimode) keepColumn() { m.preserveCol = true }

// refuseKeys is keepColumn for a command that fails while its keys are read
// (nvi v_cmd: a cancelled or unknown command, a count or buffer it does not
// take). With an operator pending the keys are its motion's, and the
// operator's own flags are up already, so the column is set. Call it before
// the operator is dropped.
func (m *vimode) refuseKeys() {
	if m.op == 0 {
		m.keepColumn()
	}
}

// commandKey dispatches one key in command mode.
func (m *vimode) commandKey(e *Engine, ev KeyEvent) {
	s := e.scr
	// ^V or ^Q is no command: nvi's v_key skips it wherever v_cmd reads a
	// key, so it says nothing and the next key runs as a command, a count
	// digit or a motion as usual (vi/vi.c K_VLNEXT; its quoting only keeps
	// the next key from being an interrupt at the tty). Nothing else
	// changes, so a message on the screen stays (D409).
	if isLiteralNextKey(ev) {
		if !m.cmdQuote {
			m.cmdQuoteIdle = m.idle()
		}
		m.cmdQuote = true
		return
	}
	m.cmdQuote = false
	s.msg, s.msgKind = "", MsgNone
	e.statusRow = ""
	// The text put back on the row for display is not a message this
	// command posted. Clearing it here lets the same words count again.
	e.rowEcho = false
	// A count that does not fit: nvi reads the rest of its digits, then
	// reports "Number larger than ..." (vi/vi.c v_count). The key that ends
	// the digits goes with the refused command (D030).
	if m.countOver && !(ev.Mods&ModCtrl == 0 && ev.Rune >= '0' && ev.Rune <= '9') {
		m.countOverflow(e)
		if !colonInterrupt(ev) {
			return
		}
		// An interrupt while the digits are read ends the command as
		// an interrupt, with no count message (v_count returns when
		// v_key gives GC_INTERRUPT). A map that keeps adding digits
		// ("map x 2x") ends this way (D159).
		s.msg, s.msgKind = "", MsgNone
	}
	// A motion's M_BERR flag belongs to the command that failed. The next
	// key starts clean, so a stale flag cannot swallow its bell.
	e.motionBerrSet = false

	if ev.Key == KeyEscape {
		m.cancelCommand(e)
		return
	}

	if ev.Mods&ModCtrl != 0 {
		if u, ok := noCountCtrlUsage[ev.Rune]; ok && m.haveCount {
			m.rejectCount(e, u)
			return
		}
		if m.illegalBuffer(e, unicode.ToUpper(ev.Rune)-'@') {
			return
		}
		if m.op != 0 && !ctrlOpMotion(ev.Rune) {
			m.rejectMotion(e, "^"+string(unicode.ToUpper(ev.Rune)), nviCtrlCmd(ev.Rune))
			return
		}
		m.ctrlKey(e, ev.Rune)
		return
	}

	// In a colon command-line edit window <CR> executes the current history
	// line in the originating screen (nvi v_cr checks SC_COMEDIT before
	// anything else, so it fires even with an operator pending). Only the
	// carriage return does this; '+' and '\n' keep their motion meanings.
	if s.comedit && (ev.Key == KeyEnter || ev.Rune == '\r') {
		m.op, m.opCount, m.opReg = 0, 0, 0
		m.reg = 0
		m.count, m.haveCount = 0, false
		e.ceditExec()
		return
	}

	// nvi seeds command-mode maps from terminfo for the paging keys
	// (cl/cl_term.c c_tklist: kpp -> ^B, knp -> ^F); Insert (kich1 -> i) is
	// a plain rune and goes through normalizeKey below. A preceding count
	// applies as it would to the typed control key.
	switch ev.Key {
	case KeyPageUp, KeyPageDown:
		r := 'b'
		if ev.Key == KeyPageDown {
			r = 'f'
		}
		if m.illegalBuffer(e, unicode.ToUpper(r)-'@') {
			return
		}
		if m.op != 0 {
			m.rejectMotion(e, "^"+string(unicode.ToUpper(r)), true)
			return
		}
		m.ctrlKey(e, r)
		return
	}

	r := normalizeKey(ev)
	if r == 0 {
		m.refuseKeys()
		return
	}

	// nvi vi/vi.c v_cmd reads [buffer][count][buffer] and then the command
	// key: after a count and a buffer, a digit or a second '"' is that key
	// ("isn't a vi command"), and a buffer named twice is an error. Either
	// way the partial command is discarded.
	late := m.reg != 0 && m.op == 0 && m.regLate
	if m.reg != 0 && m.op == 0 && (r == '"' || late && r >= '1' && r <= '9') {
		if m.regLate {
			s.msg = keyDisplay(r) + " isn't a vi command"
		} else {
			s.msg = "Only one buffer may be specified"
		}
		s.msgKind = MsgError
		m.refuseKeys()
		m.reg = 0
		m.count, m.haveCount = 0, false
		return
	}

	// Count digits. A leading '0' is the column-0 motion, not a count.
	if r >= '1' && r <= '9' || (r == '0' && m.haveCount && !late) {
		if n, ok := appendCountDigit(m.count, int(r-'0')); ok && !m.countOver {
			m.count = n
		} else {
			m.countOver = true
		}
		m.haveCount = true
		return
	}

	// govi's g commands, which are there only while the gopls option is on.
	// The second key is read before a count, a buffer or an operator is
	// refused (charArg), so that it does not run as a command of its own: the
	// r of 3gr would replace a character.
	if r == 'g' && s.opts.Bool("gopls") {
		m.pending = 'g'
		return
	}

	if u, ok := noCountUsage[r]; ok && m.haveCount {
		m.rejectCount(e, u)
		return
	}

	// <CR> and <backspace> are the commands ^M and ^H to nvi, which names
	// them in the usage message.
	key := r
	switch ev.Key {
	case KeyEnter:
		key = '\r'
	case KeyBackspace:
		key = '\b'
	}
	if m.illegalBuffer(e, key) {
		return
	}

	// A buffer named after the operator, before its motion, fails the whole
	// command; the keys after the '"' are new commands (nvi vi/vi.c
	// v_key_parse: VIM_COMBUF when reading a motion).
	if m.op != 0 && r == '"' {
		m.rejectMotion(e, "", false)
		e.scr.msg = "Buffers should be specified before the command"
		return
	}

	// After an operator, a command that is not a motion fails before it
	// reads any character argument (nvi vi/vi.c v_cmd); z, Z, [ and ] read
	// theirs first (charArg).
	if m.op != 0 && r != m.op && !opMotionKey(r) {
		if r == '.' {
			m.rejectCount(e, "") // nvi: '.' as a motion goes to usage
			return
		}
		m.rejectMotion(e, keyDisplay(r), strings.ContainsRune(nviPrintCmds, r))
		return
	}

	// A doubled operator (dd, cc, yy) is the linewise current-line form. This
	// must be checked before the operator-start case so the second key doesn't
	// just restart the operator.
	if m.op != 0 && r == m.op {
		total, ok := mulCount(effCount(m.opCount), effCount(m.count))
		if !ok {
			m.countOverflow(e)
			return
		}
		op, reg := m.op, m.opReg
		m.op, m.opCount, m.opReg = 0, 0, 0
		m.count, m.haveCount = 0, false
		// A line-mode count that runs past the last line is an error in nvi (the
		// buffer is untouched), not a clamp to EOF: "100dd" in a 5-line file
		// does nothing. db_get of the stop line fails, so the message is
		// VIM_EMPTY, "The file is empty" (M_BERR), not an end-of-file motion.
		last := s.cursor.Line + int64(total) - 1
		if last > s.lineCount() {
			e.viBerr("The file is empty")
			return
		}
		// In an empty file dd, yy, >> and << fail (nvi vi/vi.c v_motion:
		// no line 1 for the doubled form, VIM_EMPTY, M_BERR); cc and !!
		// still work.
		if s.store.Lines() == 0 && op != 'c' && op != '!' {
			e.viBerr("The file is empty")
			return
		}
		mot := lineMotion(s.cursor.Line, last)
		mot.doubled = true // dd/cc/yy: land on the first non-blank, not column 0
		m.operate(e, op, reg, mot)
		return
	}

	switch r {
	case '"':
		m.awaitReg = true
		return
	case '/', '?':
		// A search used as a motion: defer any pending operator until the search
		// line is entered (d/pat, y/pat). With no operator this is a plain search.
		if m.op != 0 {
			m.searchOp = m.op
			m.searchOpReg = m.opReg
			m.searchOpCount = effCount(m.opCount) * effCount(m.count)
			m.searchStart = s.cursor
			m.op, m.opCount, m.opReg = 0, 0, 0
			m.count, m.haveCount = 0, false
			// Until the search succeeds, its motion has failed.
			m.keepColumn()
		} else {
			m.searchOp = 0
		}
		dir := searchFwd
		if r == '?' {
			dir = searchBack
		}
		// '.' repeating an operator with a search motion does not prompt: it
		// searches again in the same direction with the last RE and no
		// offset (nvi vi/v_search.c v_exaddr, VC_ISDOT).
		if m.replaying && m.searchOp != 0 {
			m.preserveCol = false
			if err := e.runSearchLine("", dir); err != nil {
				s.msg, s.msgKind = err.Error(), MsgError
				m.keepColumn()
			}
			return
		}
		e.enterCmdline(r)
		return
	case 'd', 'c', 'y', '!', '>', '<':
		// Under secure the ! command fails as soon as it is read, before
		// its motion (nvi vi/vi.c checks V_SECURE before v_motion), so the
		// keys after it run as commands.
		if r == '!' && m.op == 0 && e.scr.opts.Bool("secure") {
			m.refuseKeys()
			m.reg = 0
			m.count, m.haveCount = 0, false
			s := e.scr
			s.msg, s.msgKind = secureBangMsg, MsgError
			e.viCommandFailed()
			return
		}
		m.startOperator(r)
		return
	case 'n', 'N':
		// n/N repeat the last search. As a plain command they move the cursor;
		// as an operator target (dn, yN) they are a search motion (QA-1).
		if m.op != 0 {
			m.searchRepeatMotion(e, r == 'N')
		} else {
			m.editKey(e, r)
		}
		return
	case 'z':
		if m.haveCount {
			m.zLine = int64(m.count)
		} else {
			m.zLine = 0
		}
		m.count, m.haveCount = 0, false
		m.zCount2, m.zCount2Set, m.zCount2Over = 0, false, false
		m.pending = 'z'
		return
	case 'r':
		// nvi (vi/v_replace.c v_replace) fails before it reads the
		// replacement character when the line is empty or the count runs
		// past its end, so the next key is a command of its own.
		if m.op == 0 {
			// nvi v_replace: an empty line is "No characters to replace"
			// (M_BERR) before the replacement is read. A count that runs
			// past the line is v_eol: "Already at end-of-line" on the last
			// character, otherwise "Movement past the end-of-line".
			if n := e.scr.lineLen(e.scr.cursor.Line); n == 0 || e.scr.cursor.Col+effCount(m.count) > n {
				m.count, m.haveCount = 0, false
				m.reg = 0
				msg := "No characters to replace"
				if n != 0 {
					msg = "Movement past the end-of-line"
					if e.scr.cursor.Col == n-1 {
						msg = "Already at end-of-line"
					}
				}
				e.viBerr(msg)
				return
			}
		}
		m.pending = r
		// v_replace refreshes before it reads the replacement character.
		// With keys waiting that paint clears VIP_S_MODELINE and does
		// not redraw, so the status row goes at the end of r.
		e.viPaintOnly(false)
		return
	case 'f', 'F', 't', 'T', 'm', '`', '\'', 'Z', '[', ']', '@', '#':
		m.pending = r
		return
	}

	// Motions (also valid as operator targets).
	if isMotionKey(r) {
		m.doMotion(e, r, 0)
		return
	}

	m.editKey(e, r)
}

// opMotionKey reports whether r, typed after an operator, is a motion (nvi
// V_MOVE) or the start of one: the plain motions, f F t T ` ' / ? n N, and
// z Z [ ], which read a second character before nvi checks them. '"' keeps
// its own handling.
func opMotionKey(r rune) bool {
	return isMotionKey(r) || strings.ContainsRune("fFtT`'/?nNzZ[]\"", r)
}

// nviPrintCmds are the printable keys that are nvi vi commands but not
// motions (vikeys[] entries with a function and no V_MOVE, and the aliases
// C D S Y); other printable keys are not vi commands.
const nviPrintCmds = "!#&:<>@AIJOPQRUXZacdimoprsuxyz~CDSY"

// ctrlOpMotion reports whether control key r (by its letter) is a motion
// after an operator: ^A ^H ^J ^M ^N ^P (nvi V_MOVE). ^C keeps its interrupt
// handling.
func ctrlOpMotion(r rune) bool {
	return strings.ContainsRune("ahjmnpc", r)
}

// nviCtrlCmd reports whether control key r (by its letter) is an nvi vi
// command; ^I ^K ^O ^Q ^S ^V ^X ^_ are not.
func nviCtrlCmd(r rune) bool {
	return strings.ContainsRune("abdefghjlmnprtuwyz\\]^", r)
}

// rejectMotion fails a pending operator whose motion key is a command that
// is not a motion: nvi vi/vi.c v_cmd reports "%s may not be used as a motion
// command" (or "%s isn't a vi command" for a key with no command) and the
// whole command is discarded, so ^F does not scroll and d^] does not push a
// tag (D029).
func (m *vimode) rejectMotion(e *Engine, name string, isCmd bool) {
	msg := name + " may not be used as a motion command"
	if !isCmd {
		msg = name + " isn't a vi command"
	}
	e.scr.msg, e.scr.msgKind = msg, MsgError
	m.op, m.opCount, m.opReg = 0, 0, 0
	m.reg = 0
	m.count, m.haveCount = 0, false
	m.zLine = 0
	m.zCount2, m.zCount2Set, m.zCount2Over = 0, false, false
}

// countOverflow refuses the command whose count does not fit, with nvi's
// message (vi/vi.c v_count); the whole partial command is discarded (D030).
func (m *vimode) countOverflow(e *Engine) {
	m.refuseKeys()
	e.scr.msg, e.scr.msgKind = viCountOverflowMsg, MsgError
	m.op, m.opCount, m.opReg = 0, 0, 0
	m.reg = 0
	m.count, m.haveCount, m.countOver = 0, false, false
	m.zLine = 0
	m.zCount2, m.zCount2Set, m.zCount2Over = 0, false, false
}

// noCountUsage and noCountCtrlUsage list the vi commands that take no count:
// the vikeys[] entries without V_CNT in nvi's vi/v_cmd.c, with their usage
// strings. (0 is a count digit once a count has started, so it is checked
// here only after "3"a"; '.' takes a count.) The control-key table is keyed
// by the letter of the KeyEvent, as ctrlKey sees it.
var noCountUsage = map[rune]string{
	'&':  "&",
	'0':  "0",
	'\'': "'['a-z]",
	'/':  "/RE[/ offset]",
	':':  ":command [| command] ...",
	'?':  "?RE[? offset]",
	'N':  "n", // sic: nvi's N entry reuses n's usage string
	'Q':  "Q",
	'U':  "U",
	'Z':  "ZZ",
	'`':  "`[`a-z]",
	'm':  "m[a-z]",
	'n':  "n",
	'u':  "u",
}

var noCountCtrlUsage = map[rune]string{
	'g':  "^G",
	'l':  "^L",
	'r':  "^R",
	't':  "^T",
	'w':  "^W",
	'z':  "^Z",
	'\\': "^\\",
	']':  "^]",
	'^':  "^^",
}

// opUsage is the usage string of an operator, reported when its motion
// carries an illegal count (nvi vi/vi.c v_cmd usage: label, which names the
// motion's parent command).
func opUsage(op rune) string {
	switch op {
	case 'c', 'd', 'y':
		return "[buffer][count]" + string(op) + "[count]motion"
	case '!':
		return "[count]![count]motion command(s)"
	case '~':
		return "[count]~[count]motion" // nvi tmotion (tildeop)
	}
	return "[count]" + string(op) + "[count]motion"
}

// rejectCount implements nvi's illegal-count check (vi/vi.c v_cmd, "Check for
// illegal count": a count without V_CNT in the command's vikeys[] flags goes
// to usage). The command is not run: the count, any buffer and any pending
// operator are discarded and the command key is consumed, so the keys that
// follow run as new commands ("3mj" reports the usage, then j moves down).
// For a motion, nvi reports the operator's usage.
func (m *vimode) rejectCount(e *Engine, usage string) {
	m.refuseKeys()
	if m.op != 0 {
		usage = opUsage(m.op)
	}
	e.scr.msg, e.scr.msgKind = "Usage: "+usage, MsgError
	m.op, m.opCount, m.opReg = 0, 0, 0
	m.reg = 0
	m.count, m.haveCount = 0, false
}

// viBufferCmds are the vi commands that take a buffer: the vikeys[]
// entries with V_OBUF in nvi's vi/v_cmd.c, and C D S Y, which nvi runs as
// their aliases c$ d$ c_ y_ (vi/vi.c v_alias). '.' takes one too: it
// replaces the buffer of the command repeated.
const viBufferCmds = "PXcdpsxyCDSY."

// illegalBuffer implements nvi's "Illegal buffer" check (vi/vi.c v_cmd): a
// buffer before a command that takes none goes to usage, as an illegal
// count does (rejectCount), and the command does not run; the keys after it
// run as new commands ("aj, "a>>, "aiX, "a^Z; D290, and ~ in D157). key is
// the command's key as nvi's vikeys[] indexes it, a control key as its
// control code. A key that is no vi command is not checked here: nvi says
// it "isn't a vi command" first. Only the command key is checked, not the
// motion of an operator. It reports whether the command was refused.
func (m *vimode) illegalBuffer(e *Engine, key rune) bool {
	if m.reg == 0 || m.op != 0 || key < 0 || int(key) >= len(viKeyTable) ||
		strings.ContainsRune(viBufferCmds, key) {
		return false
	}
	u := e.viKeyEntry(key).usage
	if u == "" {
		return false
	}
	m.rejectCount(e, u)
	return true
}

// cancelCommand implements <ESC> in vi command mode (nvi v_cmd's esc: handling).
// It abandons a partially entered command so the next key starts fresh: any
// pending operator, register selection, and count are discarded. nvi silently
// cancels a "partial" command (one where a non-numeric component -- an operator
// or register -- was entered, ISPARTIAL). A count alone is NOTPARTIAL: a raw
// bell, even with verbose. An idle <ESC> is COMMANDMODE, the M_BERR
// "Already in command mode".
func (m *vimode) cancelCommand(e *Engine) {
	m.refuseKeys()
	partial := m.op != 0 || m.reg != 0
	counted := m.haveCount
	m.op, m.opCount, m.opReg = 0, 0, 0
	m.reg = 0
	m.count, m.haveCount = 0, false
	switch {
	case partial:
	case counted:
		e.fe.Bell()
	default:
		e.viBerr("Already in command mode")
	}
}

// tagKeyError shows why a key that jumps to a tag failed. "tag not found" may
// be followed by tags-file errors, one message per line: all are shown, as
// nvi's message queue does.
func (e *Engine) tagKeyError(err error) {
	msgs := strings.Split(err.Error(), "\n")
	for _, m := range msgs[:len(msgs)-1] {
		e.msgQueue = append(e.msgQueue, queuedMsg{text: m, kind: MsgError})
	}
	k := MsgError
	if len(msgs) == 1 {
		k = msgKindOf(err) // the autowrite refusal (D362) is M_INFO
	}
	e.scr.msg, e.scr.msgKind = msgs[len(msgs)-1], k
}

// ctrlKey handles control-key commands (scrolling, movement aliases, info).
func (m *vimode) ctrlKey(e *Engine, r rune) {
	s := e.scr
	count := effCount(m.count)
	switch r {
	case 'f': // forward a full screen (nvi v_pagedown)
		m.scrollMap(e, pageOffset(count, s.windowVal()), scrollCtrlF)
	case 'b': // back a full screen (nvi v_pageup)
		m.scrollMap(e, pageOffset(count, s.windowVal()), scrollCtrlB)
	case 'd': // down half a screen (nvi v_hpagedown)
		if m.haveCount {
			s.defScroll = count
		}
		m.scrollMap(e, s.halfPage(), scrollCtrlD)
	case 'u': // up half a screen (nvi v_hpageup)
		if m.haveCount {
			s.defScroll = count
		}
		m.scrollMap(e, s.halfPage(), scrollCtrlU)
	case 'e': // scroll the screen down by rows (nvi v_linedown)
		// ^E and ^Y leave the remembered column alone (no VM_RCM flag); a
		// cursor pushed off the screen goes to it.
		m.scrollMap(e, count, scrollCtrlE)
		m.preserveCol = true
	case 'y': // scroll the screen up by rows (nvi v_lineup)
		m.scrollMap(e, count, scrollCtrlY)
		m.preserveCol = true
	case 'j', 'n': // ^J ^N: j (nvi v_down), as a motion and as a target
		m.doMotion(e, 'j', 0)
	case 'p': // ^P: k (nvi v_up)
		m.doMotion(e, 'k', 0)
	case 'g': // file information
		e.fileInfo()
		m.keepColumn()
	case 'a': // search forward for the word under the cursor
		if m.op != 0 {
			m.searchWordMotion(e)
			break
		}
		if err := e.searchCurrentWord(false); err != nil {
			s.msg, s.msgKind = err.Error(), MsgError
		}
	case '^': // switch to the alternate file
		if err := e.editAlternate(); err != nil {
			s.msg, s.msgKind = err.Error(), msgKindOf(err)
		}
	case ']': // jump to the tag for the word under the cursor
		if err := e.tagJumpWord(); err != nil {
			e.tagKeyError(err)
		}
	case 't': // pop the tag stack
		if err := e.tagPop(); err != nil {
			s.msg, s.msgKind = err.Error(), msgKindOf(err)
		}
	case 'c': // ^C: nvi's vi loop reports a consumed interrupt (vi.c "236|Interrupted")
		// and the partial command is gone. This also keeps the message visible
		// when the ^C that aborted a long operation arrives as a trailing key
		// event: commandKey cleared the message, and this restores it.
		m.refuseKeys()
		m.op, m.opCount, m.opReg = 0, 0, 0
		m.reg = 0
		s.msg, s.msgKind = e.intrMsg(), MsgError
		// "Historically, vi beeped on command level interrupts" (nvi
		// vi.c v_cmd E_INTERRUPT).
		e.fe.Bell()
	case 'w': // ^W: switch to the next split screen (nvi v_screen)
		m.keepColumn() // the screen gone to has its own
		if s.comedit {
			// You can't leave a colon command-line edit window (nvi
			// v_screen.c SC_COMEDIT).
			s.msg, s.msgKind = "Enter <CR> to execute a command, :q to exit", MsgError
			if s.ccl.prompt != ':' {
				s.msg = "Enter <CR> to run a search, :q to exit"
			}
		} else {
			e.switchScreen()
		}
	case 'l', 'r': // ^L / ^R: force a full redraw (nvi v_redraw), recovering the
		// display from tty output another program produced
		e.redrawRequested = true
		m.keepColumn()
	case '\\': // ^\ switch to ex mode (nvi v_cmd.c 034)
		e.handleCtrlBackslash()
	case 'z': // suspend editor (^Z)
		if err := e.doSuspend(false, "^Z"); err != nil {
			s.msg, s.msgKind = err.Error(), msgKindOf(err)
		}
	default:
		// ^@ ^I ^K ^O ^S ^X ^_ are not vi commands (nvi vikeys[]); nvi
		// says so, with no bell. (^V and ^Q are skipped in commandKey.)
		if !nviCtrlCmd(r) {
			s.msg, s.msgKind = keyDisplay(r&0x1f)+" isn't a vi command", MsgError
			m.refuseKeys()
			m.reg = 0 // the buffer goes too (D604)
		}
	}
	// Control commands consume any preceding count.
	m.count = 0
	m.haveCount = false
}

// searchWordMotion is ^A as an operator's motion (nvi vi/v_search.c
// v_searchw is V_MOVE): the search for the cursor word is the target, an
// exclusive search motion like d/pat (D228). As in nvi v_curword, blanks
// under the cursor are skipped first and the range starts at the word.
func (m *vimode) searchWordMotion(e *Engine) {
	s := e.scr
	op, reg := m.op, m.opReg
	m.op, m.opCount, m.opReg = 0, 0, 0
	pattern, col, ok := s.curWordPattern()
	if !ok {
		if err := e.curWordErr(); err != nil {
			s.msg, s.msgKind = err.Error(), MsgError
		}
		return
	}
	s.cursor.Col = col
	re, err := e.compilePatternFlags(pattern, true)
	if err != nil {
		s.msg, s.msgKind = err.Error(), MsgError
		return
	}
	s.setSearchDir(searchFwd)
	start := s.cursor
	target, wrapped, ok := e.searchFrom(re, start, searchFwd)
	if !ok {
		s.msg, s.msgKind = e.searchFailErr(searchFwd).Error(), MsgError
		m.keepColumn()
		return
	}
	e.noteSearchWrap(wrapped)
	if target == start {
		e.searchWrapOriginErr()
		m.keepColumn()
		return
	}
	m.operate(e, op, reg, motion{to: target, promote: true, cutReq: true})
}

// doUndoCommand implements nvi's undo. A literal 'u' (fromDot == false) toggles
// the undo/redo direction and steps; a dot-repeat (fromDot == true) steps again
// in the current direction without toggling. So 'uuu' alternates undo/redo while
// 'u..' continues in one direction until the next 'u' flips it.
func (m *vimode) doUndoCommand(e *Engine, fromDot bool) {
	// A failed vi 'u' has already toggled (v_undo sets lundo first). '.' has not.
	ok, redo := m.undoStep(e, fromDot, !fromDot)
	if ok {
		return
	}
	// nvi log_backward / log_forward: M_BERR. Verbose shows the text and
	// does not ring; otherwise only the bell.
	msg := "No changes to undo"
	if redo {
		msg = "No changes to re-do"
	}
	e.viBerr(msg)
}

// undoStep takes one undo or redo step. ok is false, and nothing changes,
// when there is nothing to undo (redo false) or to redo (redo true).
// fromDot is '.' (nvi VC_ISDOT): it does not toggle. viFailFlips is a vi
// 'u', which has already chosen its direction when the log call fails
// (v_undo). ex_undo leaves the direction unchanged when the log call fails.
func (m *vimode) undoStep(e *Engine, fromDot, viFailFlips bool) (ok, redo bool) {
	s := e.scr
	redo = !s.undone
	if !fromDot {
		redo = s.undone // literal 'u' toggles direction
	}
	var cur undo.Pos
	// Lines the step inserts or deletes move the marks and the other screens
	// on the file, and marks deleted with their lines come back.
	unhook := s.undoHooks()
	if redo {
		cur, ok = s.log.Redo()
	} else {
		cur, ok = s.log.Undo()
	}
	unhook()
	if !ok {
		if viFailFlips {
			s.undone = !redo
		}
		return false, redo
	}
	s.cursor = Pos{Line: cur.Line, Col: cur.Col}
	s.clampCursor()
	s.modified = true
	e.noteRecovery()
	s.undone = !redo
	return true, redo
}

// pageOffset is the ^F/^B scroll distance (nvi v_pagedown/v_pageup):
// count * window - 2, never less than one line. The two-line overlap is
// subtracted only once, matching historic vi.
func pageOffset(count, window int) int {
	off := count * window
	if off <= 2 {
		return 1
	}
	return off - 2
}

// scrollMap runs a screen-map scroll for a vi command (nvi vs_sm_scroll)
// and moves the cursor where the scroll puts it. A scroll that cannot move
// fails with nvi's v_eof / v_sof message and the bell.
func (m *vimode) scrollMap(e *Engine, count int, cmd scrollCmd) bool {
	s := e.scr
	if count < 1 {
		count = 1
	}
	to, keep, ok, err := s.smScroll(count, cmd)
	if err != nil {
		return false
	}
	if !ok {
		switch cmd {
		case scrollCtrlB, scrollCtrlU, scrollCtrlY, scrollZCarat:
			e.upErr(1)
		default:
			e.downErr(s.lineCount())
		}
		e.failMotionBell()
		return false
	}
	if !keep {
		s.cursor = to
	}
	return true
}

// consumeReg returns the selected register and clears the selection so it does
// not leak into the next command (vi: "x applies to the next command only).
func (m *vimode) consumeReg() rune { r := m.reg; m.reg = 0; return r }

func (m *vimode) startOperator(op rune) {
	m.op = op
	m.opCount = m.count
	m.opReg = m.consumeReg()
	m.count = 0
	m.haveCount = false
}

// doMotion computes and applies a motion key, as either cursor movement or the
// target of a pending operator.
func (m *vimode) doMotion(e *Engine, key rune, charArg rune) {
	explicit := m.haveCount
	total := effCount(m.count)
	if m.op != 0 {
		var ok bool
		if total, ok = mulCount(effCount(m.opCount), effCount(m.count)); !ok {
			m.countOverflow(e)
			return
		}
		if m.haveCount || m.opCount > 0 {
			explicit = true
		}
	}
	// A pure motion (no pending operator) records the previous context for the
	// absolute motions; an operator target (d/, dG) does not -- nvi sets the mark
	// from the command's flags, and the command there is the operator (vi/vi.c).
	prev := e.scr.cursor
	pureMotion := m.op == 0
	cls := absClassOf(key)
	var mot motion
	var ok bool
	if (key == 'w' || key == 'W') && e.useOpWord(m.op) {
		mot, ok = e.opWordForward(e.scr.cursor, total, key == 'W', m.op), true
	} else {
		mot, ok = e.computeMotion(key, total, explicit, charArg)
	}
	m.count = 0
	m.haveCount = false
	switch key {
	case '%', markCharMotion, '(', ')', '{', '}':
		mot.cutReq = true // nvi VM_CUTREQ
	}
	if pureMotion && (key == 'j' || key == 'k' || key == '$') {
		m.keepColumn() // no VM_RCM_SET flag, so not even when they fail
	}
	m.applyMotionOrOp(e, mot, ok)
	if pureMotion && ok && cls != absNone {
		e.setPrevContext(prev, e.scr.cursor, cls)
	}
}

func (m *vimode) applyMotionOrOp(e *Engine, mot motion, ok bool) {
	// "If the current line is missing, i.e. the file is empty, historic vi
	// allowed c<motion> or !<motion> to insert text. Otherwise fail --
	// most motion commands will have already failed, but some, e.g. G,
	// succeed in empty files" (nvi vi/vi.c v_motion, VIM_EMPTY, an M_BERR
	// message): dG yG >G d} d'a in an empty file ring the bell (D375).
	if ok && m.op != 0 && m.op != 'c' && m.op != '!' && e.scr.store.Lines() == 0 {
		e.motionBerr("The file is empty")
		ok = false
	}
	if !ok {
		if !mot.quiet {
			e.failMotionBell()
		} else {
			e.motionBerrSet = false
		}
		if m.op != 0 {
			m.keepColumn() // the operator's motion failed
		}
		m.op, m.opCount, m.opReg = 0, 0, 0
		return
	}
	if m.op != 0 {
		op, reg := m.op, m.opReg
		m.op, m.opCount, m.opReg = 0, 0, 0
		m.operate(e, op, reg, mot)
		return
	}
	e.scr.cursor = mot.to
	e.scr.clampCursor()
}

// charArg handles the character following an f/F/t/T/r/m/`/'/Z/[/]/@/z
// command, or govi's g.
func (m *vimode) charArg(e *Engine, ev KeyEvent) {
	key := m.pending
	m.pending = 0
	if key == 'r' {
		m.replaceArg(e, ev)
		return
	}
	if key == '@' {
		// @'s buffer name is read as the one after '"' (nvi V_RBUF).
		name, more := m.bufferNameKey(e, ev)
		switch {
		case more:
			m.pending = '@'
		case name != 0:
			m.atErr = !e.execBuffer(name)
			if m.atErr {
				// A count left for the buffer's first command goes with
				// the failed @ (nvi v_at pushes it only on success).
				m.count, m.haveCount = 0, false
			}
		}
		return
	}
	// The character is read as nvi's v_cmd reads every key of a command
	// (vi/vi.c KEY and v_key): taken as typed, a control character too, so
	// f^A looks for a ^A, not an "a". ^V is skipped and quotes the next key,
	// which only keeps an interrupt key from interrupting: a second ^V
	// quotes again and <escape> still cancels.
	quoted := m.charQuote
	m.charQuote = false
	if isLiteralNextKey(ev) {
		m.charQuote = true
		m.pending = key
		return
	}
	if !quoted && colonInterrupt(ev) {
		// An interrupt ends the command (v_key E_INTERRUPT; vi.c "236|
		// Interrupted").
		e.scr.msg, e.scr.msgKind = "Interrupted", MsgError
		m.refuseKeys()
		m.zLine = 0
		m.zCount2, m.zCount2Set, m.zCount2Over = 0, false, false
		m.count, m.haveCount = 0, false
		m.reg = 0
		m.op, m.opCount, m.opReg = 0, 0, 0
		return
	}
	// A raw <newline> (^J) is the character \n and <Enter> is \r: f/t
	// search for them in vain. ^@ is the character NUL: f^@ finds one in
	// the line, m^@ sets a mark of that name.
	c, ok := literalRune(ev)
	if ev.Key == KeyEscape || ev.Rune == 0x1b {
		// <escape> for the character cancels the whole command, count,
		// buffer and operator with it (nvi vi/vi.c v_cmd KEY -> esc; and
		// vi/v_replace.c, where r<escape> just returns), so the count does
		// not carry over to the next command.
		m.refuseKeys()
		m.zLine = 0
		m.zCount2, m.zCount2Set, m.zCount2Over = 0, false, false
		m.count, m.haveCount = 0, false
		m.reg = 0
		m.op, m.opCount, m.opReg = 0, 0, 0
		return // cancel
	}
	if !ok {
		return // a key with no character (an arrow, a function key)
	}
	switch key {
	case 'f', 'F', 't', 'T':
		m.findCmd, m.findChar = key, c
		m.doMotion(e, key, c)
	case 'm':
		e.scr.marks.Set(c, mark.Mark{Line: e.scr.cursor.Line, Col: e.scr.cursor.Col})
		m.keepColumn()
	case '`':
		m.doMotion(e, markCharMotion, c)
	case '\'':
		m.doMotion(e, markLineMotion, c)
	case 'Z':
		if m.op != 0 {
			if c == 'Z' {
				m.rejectMotion(e, "Z", true)
			} else {
				m.rejectCount(e, "")
			}
			return
		}
		m.keepColumn() // ZZ has no VM_RCM flag, Zx is refused
		switch c {
		case 'Z': // ZZ: write if modified, then quit (nvi v_zexit)
			def, _ := findCmd("xit")
			if err := e.exXit(&exCmd{def: def, noBang: true}); err != nil {
				e.scr.msg, e.scr.msgKind = err.Error(), MsgError
			}
		default:
			// nvi has only ZZ; any other Z<x> (e.g. ZQ) fails with Z's
			// usage and no bell (vi/vi.c v_cmd, the '[' ']' 'Z' special
			// case).
			e.scr.msg, e.scr.msgKind = "Usage: ZZ", MsgError
		}
	case '[', ']':
		// Only [[ and ]] are commands; any other second key fails with
		// the usage, an M_ERR message and no bell (nvi vi/vi.c v_cmd,
		// the '[' ']' 'Z' special case: v_emsg VIM_USAGE). After an
		// operator the usage is the operator's.
		switch {
		case c == '[' && key == '[':
			m.doMotion(e, sectionBackMotion, 0)
		case c == ']' && key == ']':
			m.doMotion(e, sectionFwdMotion, 0)
		default:
			m.rejectCount(e, string(key)+string(key))
		}
	case 'g':
		if m.op != 0 {
			m.rejectMotion(e, "g", true)
			return
		}
		run := goplsKeys[c]
		if run == nil || m.haveCount || m.reg != 0 {
			m.rejectCount(e, goplsKeyUsage.usage)
			return
		}
		if err := run(e, &exCmd{}); err != nil {
			e.tagKeyError(err)
		}
	case 'z':
		if c >= '0' && c <= '9' {
			if n, ok := appendCountDigit(m.zCount2, int(c-'0')); ok && !m.zCount2Over {
				m.zCount2 = n
			} else {
				m.zCount2Over = true
			}
			m.zCount2Set = true
			m.pending = 'z'
			return
		}
		if m.zCount2Over {
			// nvi reads z's second count with v_count too (vi/vi.c).
			m.countOverflow(e)
			return
		}
		if m.op != 0 {
			// nvi reads z's type character, then fails: z is no motion.
			m.rejectMotion(e, "z", true)
			return
		}
		prev := e.scr.cursor
		if !strings.ContainsRune("\r\n+^.-", c) {
			m.cmdErr = true // an unknown z type fails (nvi v_z)
		}
		if e.screenPosition(m, c, m.zLine, m.zLine != 0, m.zCount2, m.zCount2Set) {
			// z is VM_RCM_SETFNB (nvi vi/v_cmd.c): the cursor goes to the
			// first nonblank of its line, whatever the column was.
			e.scr.cursor.Col = e.scr.nviNonblank(e.scr.cursor.Line)
		}
		// z is V_ABS_L: set the previous context if the line changed.
		e.setPrevContext(prev, e.scr.cursor, absLine)
		m.zLine = 0
		m.zCount2, m.zCount2Set, m.zCount2Over = 0, false, false
	case '#':
		count := effCount(m.count)
		m.count, m.haveCount = 0, false
		var delta int64
		switch c {
		case '+', '#':
			delta = 1
		case '-':
			delta = -1
		default:
			// nvi vi/v_increment.c: v_emsg(VIM_USAGE), a message and no
			// bell.
			e.scr.msg, e.scr.msgKind = "Usage: [count]# +|-|#", MsgError
			return
		}
		if err := e.editIncrement(delta, count); err != nil {
			e.scr.msg, e.scr.msgKind = err.Error(), MsgError
		} else {
			m.changed = true
		}
	}
}

// replaceArg handles the key read for r's character (nvi vi/v_replace.c
// v_replace). The character is taken as typed, control characters too
// (r^A puts a ^A); ^V quotes the next key, so r^V<Esc> and r^V<CR> put an
// <escape> and a carriage return in the line. <CR> and <newline> split the
// line instead, a quoted <CR> excepted. An unquoted <escape> or ^C cancels
// the count and buffer, but nvi's r still succeeds without reading a
// character: it becomes the dot command, and '.' then replaces with the
// character of the last r (vip->rlast), so "rxw3r<Esc>." puts three x.
// Before any r had a character nvi's '.' writes a NUL; govi fails instead.
func (m *vimode) replaceArg(e *Engine, ev KeyEvent) {
	s := e.scr
	quoted := m.rQuote
	m.rQuote = false
	if !quoted && isLiteralNextKey(ev) {
		m.rQuote = true
		m.pending = 'r'
		return
	}
	total := effCount(m.count)
	m.count, m.haveCount = 0, false
	var c rune
	split := false
	switch {
	case !quoted && (ev.Key == KeyEscape || colonInterrupt(ev)):
		if !m.replaying {
			m.reg = 0
			m.op, m.opCount, m.opReg = 0, 0, 0
			m.yanked = true // sets dot without changing the buffer
			if ev.Key != KeyEscape {
				s.msg, s.msgKind = "Interrupted", MsgError
			}
			return
		}
		if !s.rLastSet {
			e.fe.Bell()
			return
		}
		c = s.rLast
		split = c == '\n' || c == '\r'
	default:
		r, ok := literalRune(ev)
		if !ok {
			return
		}
		c = r
		split = c == '\n' || c == '\r' && !quoted
		s.rLast, s.rLastSet = c, true
	}
	e.replaceChar(c, total, split, m)
}

// execBuffer implements @<buffer>: run the named register's contents as vi
// commands (nvi vi/v_at.c). @@ (or @*) repeats the last executed buffer. Any
// character names a buffer, as for "; one never filled is "Buffer X is
// empty". The messages are nvi's M_ERR ones, which ring no bell. It reports
// false when the buffer could not be run.
//
// nvi's v_at sets SC_AT_SET before it looks at the buffer but saves the
// name only after, so after a failed @b its @@ says "Buffer ^@ is empty".
// govi records the name first, as nvi's ex_at does for :@, so @@ repeats
// the failure on b.
func (e *Engine) execBuffer(name rune) bool {
	s := e.scr
	if name == '@' || name == '*' {
		if s.lastAtBuf == 0 {
			s.msg, s.msgKind = "No previous buffer to execute", MsgError
			return false
		}
		name = s.lastAtBuf
	}
	s.lastAtBuf = name
	txt := s.regs.Get(name)
	if txt.Empty() {
		s.msg, s.msgKind = "Buffer "+keyDisplay(name)+" is empty", MsgError
		return false
	}
	var rs []rune
	for i, ln := range txt.Lines {
		if i > 0 {
			rs = append(rs, '\n')
		}
		rs = append(rs, ln.Unpack()...)
	}
	// A linewise buffer ends every line with a <newline>, including the last
	// (nvi v_at.c, CB_LMODE). A charwise buffer joins lines without a trailer.
	if txt.Kind == register.LineWise {
		rs = append(rs, '\n')
	}
	// The <newline>s go in as ^J, not as <carriage-return>: in command mode
	// ^J is j, which keeps the column, where <CR> is + (nvi v_at.c pushes
	// '\n'). Insert mode and the colon line take ^J as a line end, too.
	// A buffer that runs itself (`"ayy@a` on a line "@a") would nest without
	// end. nvi pushes the keys onto its input queue and loops for ever;
	// govi's replay recurses, so it stops at maxAtDepth with an error and
	// drops every key still queued by the enclosing @ buffers, instead of
	// overflowing the Go stack (D279, decided 2026-12-07: not an nvi feature,
	// use a limit no real command can reach).
	if e.atDepth >= maxAtDepth {
		e.atAbort = true
		e.scr.msg, e.scr.msgKind = "@ buffers nested too deeply; execution stopped", MsgError
		e.fe.Bell()
		return false
	}
	// @ itself sets the column j and k go back to (VM_RCM_SET), before the
	// buffer's commands, which then set or keep it as they would when typed.
	s.setRCM()
	s.desiredEOL = false
	outer := e.atBufferRunes
	e.atBufferRunes = true
	e.atDepth++
	e.replayAtBuffer(rs)
	e.atDepth--
	e.atBufferRunes = outer
	if !e.vi.pendingState() {
		e.vi.keepColumn()
	}
	if e.atDepth == 0 {
		e.atAbort = false
	}
	return true
}

// maxAtDepth is how deeply @ buffers may run inside one another. Real use
// nests a few levels (a buffer that calls another); only a buffer that runs
// itself, directly or through others, gets near this, and in nvi such a
// buffer never ends.
const maxAtDepth = 10000

// screenPosition implements [line]z[window]<type> (nvi v_z.c). The window
// size, when given, shrinks the map to that many rows (vs_crel) before the
// line is placed; it stays that small until the cursor moves far enough
// away or the window option is set.
func (e *Engine) screenPosition(m *vimode, typ rune, line int64, haveLine bool, win int, haveWin bool) bool {
	s := e.scr
	switch typ {
	case '\r', '\n', '+', '^', '.', '-':
	default:
		// nvi v_z: any other type character is z's usage, no bell.
		s.msg, s.msgKind = "Usage: [line]z[window_size][-|.|+|^|<CR>]", MsgError
		return false
	}
	target := s.cursor.Line
	if haveLine {
		if line < 1 {
			line = 1
		}
		if line > s.lineCount() {
			line = s.lineCount()
		}
		target = line
		s.cursor.Line = target
		s.clampCursor()
	}
	if haveWin && win > 0 {
		if w := s.windowVal(); win > w {
			win = w
		}
		if win > s.rows {
			win = s.rows
		}
		s.minMapRows = win
		s.mapRows = win
	}
	switch typ {
	case '\r', '\n':
		s.smFillTop(target)
	case '+':
		// [line]z+ puts the line at the top; a bare z+ scrolls forward a
		// map (Z_PLUS, t_rows rows), the cursor to the first new line.
		if !haveLine {
			return m.scrollMap(e, s.mapH(), scrollZPlus)
		}
		s.smFillTop(target)
	case '^':
		// A bare z^ scrolls backward a map (Z_CARAT). [line]z^ shows the
		// screen before the one that ends with the line, keeping historic
		// vi's off-by-one (nvi v_z.c): the line goes at the bottom, the line
		// then on the top row (T, even when only its later rows show) goes
		// at the bottom in its turn, and the cursor goes to T. Near the start
		// of the file either fill may put line 1 at the top instead.
		if !haveLine {
			return m.scrollMap(e, s.mapH(), scrollZCarat)
		}
		s.smFillBottom(target)
		t := s.hmap().lno
		s.smFillBottom(t)
		s.cursor.Line = t
		s.clampCursor()
	case '.':
		s.smFillMiddle(target)
	case '-':
		s.smFillBottom(target)
	}
	return true
}

// editKey handles single-key edit and miscellaneous commands.
func (m *vimode) editKey(e *Engine, r rune) {
	s := e.scr
	switch r {
	case ':':
		e.enterCmdline(':')
	case '/':
		e.enterCmdline('/')
	case '?':
		e.enterCmdline('?')
	case 'n':
		if err := e.repeatSearch(false); err != nil {
			s.msg, s.msgKind = err.Error(), MsgError
		}
	case 'N':
		if err := e.repeatSearch(true); err != nil {
			s.msg, s.msgKind = err.Error(), MsgError
		}
	case 'Q':
		e.enterExMode()
	case 'U':
		m.restoreLine(e)
	case 'u':
		s.uCcnt = s.ccnt // nvi v_undo: VIP(sp)->u_ccnt = sp->ccnt
		m.doUndoCommand(e, false)
	case '.':
		m.repeatDot(e)
	case 'x':
		m.xchar = true // nvi v_xchar: "No characters to delete"
		e.synthOperator(m, 'd', 'l')
		m.xchar = false
		m.preserveCol = false // no motion of v_motion's that could fail
	case 'X':
		e.synthOperator(m, 'd', 'h')
		m.preserveCol = false
	case 'D':
		// nvi ignores a count on D (delete to end of the current line only);
		// "2D" does not also take the next line as vim would.
		m.count, m.haveCount = 0, false
		e.synthOperator(m, 'd', '$')
	case 'C':
		e.synthOperator(m, 'c', '$')
	case 'Y':
		e.synthLineOperator(m, 'y')
	case 'S':
		e.synthLineOperator(m, 'c')
	case 's':
		m.subst = true // v_subst, not v_change: no LOG_CORRECT
		e.synthOperator(m, 'c', 'l')
		m.subst = false
	case 'p':
		e.put(m, true)
	case 'P':
		e.put(m, false)
	case 'J':
		e.joinLines(m)
	case '~':
		if s.opts.Bool("tildeop") {
			m.startOperator('~')
		} else {
			e.toggleCase(m)
		}
	case '&':
		// & does not set dot (nvi v_cmd.c: no V_DOT), so "&." repeats the
		// command before it, if any.
		if err := e.repeatSubst(); err != nil {
			s.msg, s.msgKind = err.Error(), MsgError
		}
	case 'i':
		e.enterInsert(m, s.cursor, false, 'i')
	case 'I':
		// nvi v_iI: nonblank(), which on an all-blank line is its last
		// blank, so I inserts before that blank.
		s.cursor.Col = s.nviNonblank(s.cursor.Line)
		e.logCorrect(s.cursor)
		e.enterInsert(m, s.cursor, false, 'I')
	case 'a':
		c := s.cursor
		if s.lineLen(c.Line) > 0 {
			c.Col++
		}
		e.enterInsert(m, c, false, 'a')
	case 'A':
		c := s.cursor
		c.Col = s.lineLen(c.Line)
		// nvi v_iA puts the cursor on the last character and re-logs it
		// (LOG_CORRECT) before appending, so u returns there; not from
		// inside a map.
		if !e.mappedKeysWaiting() {
			s.cursor.Col = max(c.Col-1, 0)
		}
		e.logCorrect(s.cursor)
		e.enterInsert(m, c, false, 'A')
	case 'o':
		e.openLine(m, true)
	case 'O':
		e.openLine(m, false)
	case 'R':
		e.enterInsert(m, s.cursor, true, 'R')
	default:
		// An unbound command key, e.g. ^? (the DEL/delete key). nvi reports
		// this, with no bell (an M_ERR message, vi/vi.c v_cmd), and drops
		// the count and the buffer: 3gj moves one line (D604).
		s.msg, s.msgKind = keyDisplay(r)+" isn't a vi command", MsgError
		m.refuseKeys()
		m.count, m.haveCount = 0, false
		m.reg = 0
	}
}

// keyDisplay renders a key in vi's caret notation for messages: ^? for DEL,
// ^X for other control codes, the character itself otherwise.
func keyDisplay(r rune) string {
	switch {
	case r == register.NulName:
		return "^@"
	case r < 0 || !utf8.ValidRune(r):
		return string(utf8.RuneError)
	case r == 0x7f:
		return "^?"
	case r < 0x20:
		return "^" + string(rune('@'+r))
	default:
		return string(r)
	}
}

// restoreLine implements U (nvi vi/v_undo.c v_Undo, common/log.c
// log_setline): put the current line back as it was before the newest run of
// changes that ended on it (undo.Log.LineUndo). Only the line's text comes
// back; lines those changes inserted or deleted stay, so U after dd changes
// nothing, U after J brings back the first line and not the joined one, and U
// after o or p keeps the new line (o's emptied). The cursor goes to column 0
// of the line.
//
// When the changes touched only this line, they are undone one by one and a
// following u redoes the oldest, as in nvi ("xxxUu" leaves one x done). When
// they also inserted or deleted lines, nvi's following u replays all of them
// again over the restored line (ddUu deletes a second line, yyjpUu puts the
// line twice, JUu fails "unable to delete line 2"); that is not copied. govi
// logs the restored text as a change of its own, so u undoes the U.
//
// One difference is kept on purpose: nvi's cc and S delete and re-insert the
// line, so its U then empties the line (catalog D010, an nvi bug); govi's cc
// logs the text change, so U brings the original line back.
func (m *vimode) restoreLine(e *Engine) {
	s := e.scr
	// U neither sets dot nor counts as an undo for '.' (nvi v_Undo has no
	// V_DOT and leaves u_ccnt alone), so a following '.' repeats the last
	// change: "xxU." deletes one character.
	line := s.cursor.Line
	if !s.log.CanUndo() {
		// nvi log_setline: with nothing logged it fails with no message,
		// so no bell either; a failed command still discards the rest of
		// a map.
		m.cmdErr = true
		return
	}
	n, img, found, pure := s.log.LineUndo(line)
	switch {
	case pure:
		unhook := s.undoHooks() // see doUndoCommand
		for range n {
			s.log.Undo()
		}
		unhook()
		if n > 0 {
			s.modified = true
			e.noteRecovery()
			s.undone = true // a following 'u' redoes the oldest step
		}
	case found && !slices.Equal(img, s.lineRunes(line)):
		e.beginChange()
		s.setLine(line, cloneR(img))
		s.rptChange(line) // nvi log_setline
		e.endChange()
	}
	s.cursor = Pos{Line: line, Col: 0}
	s.clampCursor()
}

// repeatDot replays the last buffer-changing command. A count before '.'
// overrides the count baked into the recorded command.
func (m *vimode) repeatDot(e *Engine) {
	// A '.' that is the very next command after a 'u' (or after a '.' that
	// repeated one) steps again in the current direction (nvi vi/vi.c
	// v_cmd: u_ccnt == ccnt). Any other command in between ends that, and
	// '.' repeats the last change instead: "xuj." deletes on the next line.
	// The repeated command is 'u', which ignores any count or buffer, so a
	// leading count on '.' does a single step (matching nvi).
	if s := e.scr; s.uCcnt != 0 && s.uCcnt+1 == s.ccnt {
		m.count, m.haveCount = 0, false
		m.reg = 0
		s.uCcnt = s.ccnt
		m.doUndoCommand(e, true)
		return
	}
	s := e.scr
	if len(s.dot) == 0 {
		s.msg, s.msgKind = "No command to repeat", MsgError // nvi vi/vi.c v_cmd
		m.refuseKeys()
		// The count and buffer go with the failed command. A count left
		// behind kept the command pending: "2." then x deleted two
		// characters, and "2." then dd was recorded as "2.dd", a dot
		// command that ran itself until the stack overflowed.
		m.count, m.haveCount = 0, false
		m.reg = 0
		return
	}
	if m.replaying {
		// A dot command never holds a '.' command; if one got in, running
		// it would nest without end, and a stack overflow is fatal.
		m.count, m.haveCount = 0, false
		m.reg = 0
		return
	}
	// A buffer on '.' replaces the dot command's buffer and is kept for later
	// dots (nvi vi/vi.c v_cmd: dp->buffer = vp->buffer). nvi then copies the
	// whole saved command over the typed one, flags included, so a dot
	// command that had no buffer still uses none: dw then "b. deletes into
	// the unnamed buffer. The typed buffer never leaks into the replay.
	if m.reg != 0 {
		if ri, cmd := dotRegIndex(s.dot); ri >= 0 {
			s.dot[ri].Rune = m.reg
			// A repeated put of a numbered buffer puts the next one (nvi
			// v_put inc_buf), from the new buffer too: "1p then "2. puts "3.
			s.dotPutReg = 0
			if p := s.dot[cmd]; (p.Rune == 'p' || p.Rune == 'P') && m.reg >= '1' && m.reg <= '9' {
				s.dotPutReg = m.reg
			}
		}
		m.reg = 0
	}
	// '.' after a numbered-register put walks the delete ring: "1p, ., . puts
	// "1, "2, "3 (historic vi). Advance the register (capped at "9) and rewrite
	// the recorded digit before replaying. dotPutReg being set guarantees the
	// dot command really is a numbered put, so the rewrite is safe.
	if s.dotPutReg >= '1' && s.dotPutReg <= '9' {
		if s.dotPutReg < '9' {
			s.dotPutReg++
		}
		setDotPutDigit(s.dot, s.dotPutReg)
	}
	// A count on '.' replaces the dot command's count and is kept for later
	// dots (nvi vi/vi.c v_cmd sets dp->count, and DOT is the saved command
	// itself), so "x3.." deletes 1, 3, 3.
	if m.haveCount {
		s.dot = dotWithCount(s.dot, m.count)
	}
	events := s.dot
	m.count, m.haveCount = 0, false

	saved := append([]KeyEvent(nil), events...)
	m.replaying = true
	for i := 0; i < len(saved); {
		// Typed text in the replayed insert goes in as one splice per run
		// of plain keys, not a line copy per key (see plainKeyRun).
		if n := m.plainKeyRun(e, saved[i:]); n > 0 {
			m.typeRuns(e, saved[i:i+n])
			i += n
			continue
		}
		if n := pasteRun(saved[i:]); n > 0 && m.inserting {
			m.insertPaste(e, saved[i:i+n])
			i += n
			continue
		}
		m.key(e, saved[i])
		i++
		// The recorded keys are one command, which stays pending until its
		// last key. If it is over before that, it failed (56. of a C past
		// the end): nvi's '.' re-runs the one command and stops there, so
		// the keys left are dropped rather than run as new commands.
		if i < len(saved) && !m.pendingState() {
			break
		}
	}
	m.replaying = false
	if !m.pendingState() {
		m.keepColumn() // the repeated command has set the column, or kept it
	}
}

// setDotPutDigit rewrites the register digit of a recorded numbered-register
// put ('"' followed by a digit) to d, so a repeated '.' advances the delete
// ring. The caller guarantees the events are such a put.
func setDotPutDigit(events []KeyEvent, d rune) {
	for i := 0; i+1 < len(events); i++ {
		if events[i].Rune == '"' {
			events[i+1].Rune = d
			return
		}
	}
}

// dotWithCount returns the recorded dot command with its count replaced by n,
// as nvi's '.' does with a new count (vi/vi.c v_cmd: dp->count = vp->count).
// The keys are ["x][count]["x]cmd...; the command's count digits are
// replaced. If cmd is an operator, the digits of a count given to its motion
// are dropped: nvi sets DOTMOTION->count to 1 when '.' has a count
// (vi/vi.c, "if a dot command gets a new count, any motion component goes
// away"), so "d2j3." deletes with 3dj, not 3d2j.
func dotWithCount(events []KeyEvent, n int) []KeyEvent {
	plain := func(i int) rune {
		if i < len(events) && events[i].Key == KeyNone && events[i].Mods == 0 {
			return events[i].Rune
		}
		return 0
	}
	// skipDigits returns the index past a count starting at i (a count starts
	// with 1-9; a leading 0 is the column-0 motion).
	skipDigits := func(i int) int {
		if r := plain(i); r < '1' || r > '9' {
			return i
		}
		for i++; plain(i) >= '0' && plain(i) <= '9'; i++ {
		}
		return i
	}
	skipReg := func(i int) int {
		if plain(i) == '"' && i+1 < len(events) {
			return i + 2
		}
		return i
	}
	r1 := skipReg(0)
	c1 := skipDigits(r1)
	cmd := skipReg(c1)
	out := make([]KeyEvent, 0, len(events)+4)
	out = append(out, events[:r1]...)
	for _, d := range itoaRunes(n) {
		out = append(out, KeyEvent{Rune: d})
	}
	out = append(out, events[c1:cmd]...)
	if cmd >= len(events) {
		return out
	}
	if plain(cmd) == 'D' && cmd+1 == len(events) {
		// nvi ignores a count typed on D but stores D as its alias d$
		// (vi/vi.c v_cmd, v_alias), so a count on '.' does apply: "D3."
		// is 3d$.
		return append(out, KeyEvent{Rune: 'd'}, KeyEvent{Rune: '$'})
	}
	out = append(out, events[cmd])
	rest := cmd + 1
	switch plain(cmd) {
	case 'c', 'd', 'y', '<', '>', '!', '~':
		// A recorded command is one command, so a '~' followed by more keys
		// was the tildeop operator.
		rest = skipDigits(rest)
	}
	return append(out, events[rest:]...)
}

// dotRegIndex returns the index in the recorded dot command of its buffer
// name, or -1 when it has none, and the index of the command key. The keys
// are ["x][count]["x]cmd... as in dotWithCount.
func dotRegIndex(events []KeyEvent) (reg, cmd int) {
	plain := func(i int) rune {
		if i < len(events) && events[i].Key == KeyNone && events[i].Mods == 0 {
			return events[i].Rune
		}
		return 0
	}
	reg, i := -1, 0
	if plain(0) == '"' && len(events) > 1 {
		reg, i = 1, 2
	}
	if r := plain(i); r >= '1' && r <= '9' {
		for i++; plain(i) >= '0' && plain(i) <= '9'; i++ {
		}
	}
	if plain(i) == '"' && i+1 < len(events) {
		reg, i = i+1, i+2
	}
	if i >= len(events) {
		return -1, 0
	}
	return reg, i
}

func itoaRunes(n int) []rune {
	if n <= 0 {
		return nil
	}
	var rev []rune
	for n > 0 {
		rev = append(rev, rune('0'+n%10))
		n /= 10
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

// beginChange / endChange bracket a buffer mutation as one undo unit. A
// vi command run from a map joins the map's undo event (undo.Log.BeginJoin).
func (e *Engine) beginChange() {
	pos := undo.Pos{Line: e.scr.cursor.Line, Col: e.scr.cursor.Col}
	if e.logCorrectSet {
		e.logCorrectSet = false
		pos = undo.Pos{Line: e.logCorrectAt.Line, Col: e.logCorrectAt.Col}
	}
	if e.vi != nil && e.vi.cmdMapped {
		e.scr.log.BeginJoin(pos)
		return
	}
	e.scr.log.Begin(pos)
}

// settleUndo fixes the redo cursor of the newest change at the current
// cursor (undo.Log.Settle; nvi log_cursor).
func (e *Engine) settleUndo() {
	e.scr.log.Settle(undo.Pos{Line: e.scr.cursor.Line, Col: e.scr.cursor.Col})
}

// logCorrect is nvi's LOG_CORRECT (vi/v_itxt.c) for A, I, o, O and c: unless
// more keys of a map are waiting, they log the cursor again at pos before
// changing anything. For a command run from a map (beginChange) that
// log_cursor ends the map's undo event, and the change starts a new one at
// pos (D283). A typed command's change set begins at pos, so u puts the
// cursor there: column 0 of the line o or O was typed on, the start of a c
// range, I's first nonblank (D292).
func (e *Engine) logCorrect(pos Pos) {
	if e.mappedKeysWaiting() {
		return
	}
	if e.vi != nil && e.vi.cmdMapped {
		e.scr.log.Settle(undo.Pos{Line: pos.Line, Col: pos.Col})
		return
	}
	e.logCorrectAt, e.logCorrectSet = pos, true
}

func (e *Engine) endChange() {
	// nvi sets F_MODIFIED, starts the recovery file and clears F_UNDO in
	// the line functions (common/vi_db.c db_set, db_append, db_insert,
	// db_delete; common/log.c log_line), not in the commands. A bracket in
	// which no line was set, inserted or deleted (a :s or :g that matched
	// nothing, a :s whose every c question was answered n, a failed command)
	// leaves the file's modified state, its recovery file and the direction
	// of the next u as they were (D456, D347). Checking mutSeq (instead of
	// log.Pending) also preserves a :w inside :g (e.g. :g/h/s/h/j/|w) when
	// the outer :g bracket closes.
	e.scr.log.End(undo.Pos{Line: e.scr.cursor.Line, Col: e.scr.cursor.Col})
	if e.scr.mutSeq == e.scr.ackedMutSeq {
		return
	}
	e.scr.ackedMutSeq = e.scr.mutSeq
	if e.scr.modified {
		e.noteRecovery()
	}
	// A committed buffer change starts a fresh undo group: the next 'u' should
	// undo it (nvi common/log.c log_line clears F_UNDO).
	e.scr.undone = false
	e.scr.uCcnt = 0
}

// normalizeKey maps special keys to their command-mode rune equivalents so the
// dispatch can treat them uniformly.
func normalizeKey(ev KeyEvent) rune {
	switch ev.Key {
	case KeyLeft, KeyBackspace:
		return 'h'
	case KeyRight:
		return 'l'
	case KeyDown:
		return 'j'
	case KeyUp:
		return 'k'
	case KeyHome:
		// nvi maps the terminal's khome key to '^' (first nonblank,
		// cl/cl_term.c "go to sol"), not vim's column 0.
		return '^'
	case KeyEnd:
		return '$'
	case KeyEnter:
		return '+'
	case KeyDelete:
		return 'x'
	case KeyInsert:
		// nvi maps the terminal's kich1 key to 'i' (cl/cl_term.c).
		return 'i'
	case KeyEscape:
		return 0 // cancel; handled by state reset
	case KeyNone:
		return ev.Rune
	}
	return ev.Rune
}
