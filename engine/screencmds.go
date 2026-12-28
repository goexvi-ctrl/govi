package engine

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"govi/engine/register"
)

// Background-screen and resize commands: :bg, :fg/:Fg, :resize, :display screens
// (nvi ex/ex_screen.c, ex/ex_display.c, vi/vs_split.c vs_fg/vs_bg/vs_swap/
// vs_resize).

// sortScreens re-sorts the displayed-screen list into display order and keeps
// e.cur pointing at the active screen.
func (e *Engine) sortScreens() {
	active := e.scr
	sort.SliceStable(e.screens, func(i, j int) bool {
		a, b := e.screens[i], e.screens[j]
		if a.roff != b.roff {
			return a.roff < b.roff
		}
		return a.coff < b.coff
	})
	for i, s := range e.screens {
		if s == active {
			e.cur = i
			break
		}
	}
	e.scr = e.screens[e.cur]
}

// takeBg removes and returns a background screen: the first one when name is
// empty, otherwise the one whose file name matches in full or by last component
// (nvi vs_getbg). Returns nil when there is no match.
func (e *Engine) takeBg(name string) *screen {
	idx := -1
	switch {
	case name == "":
		if len(e.bg) > 0 {
			idx = 0
		}
	default:
		for i, s := range e.bg {
			if s.name == name {
				idx = i
				break
			}
		}
		if idx < 0 {
			for i, s := range e.bg {
				if filepath.Base(s.name) == name {
					idx = i
					break
				}
			}
		}
	}
	if idx < 0 {
		return nil
	}
	s := e.bg[idx]
	e.bg = append(e.bg[:idx], e.bg[idx+1:]...)
	return s
}

// exBg implements :bg -- background the current screen and switch to the next
// displayed one (nvi vs_bg). It is refused when only one screen is displayed.
func (e *Engine) exBg(c *exCmd) error {
	if len(e.screens) <= 1 {
		return fmt.Errorf("You may not background your only displayed screen")
	}
	e.discardCurrentScreen(true)
	e.noteFileScreen() // nvi vs_bg sets SC_SSWITCH
	return nil
}

// exFg implements :fg [file] and :Fg [file]. :fg swaps the current screen with a
// background screen, taking over its geometry and sending the current screen to
// the background (nvi vs_swap). :Fg brings a background screen back as a new
// horizontal split (nvi vs_fg with E_NEWSCREEN).
func (e *Engine) exFg(c *exCmd) error {
	name := trimExBlanks(c.arg)
	if c.newScreen {
		if err := e.fgNewScreen(name); err != nil {
			return err
		}
		e.noteFileScreen() // nvi :Fg sets SC_SSWITCH
		return nil
	}
	nsp := e.takeBg(name)
	if nsp == nil {
		return e.noBgError(name)
	}
	s := e.scr
	e.replaceScreen(s, nsp)
	e.bg = append(e.bg, s) // the displaced screen goes to the background
	e.noteFileScreen()     // nvi vs_swap sets SC_SSWITCH
	return nil
}

// replaceScreen puts the background screen nsp (already taken off e.bg) on the
// display in place of the active screen s, with s's geometry, and makes it the
// active screen (nvi vs_swap). The caller decides what becomes of s.
func (e *Engine) replaceScreen(s, nsp *screen) {
	nsp.roff, nsp.coff, nsp.rows, nsp.cols = s.roff, s.coff, s.rows, s.cols
	nsp.mapRows = nsp.rows
	nsp.minMapRows = nsp.rows
	nsp.defScroll = splitScroll(nsp.rows)
	for i, sc := range e.screens {
		if sc == s {
			e.screens[i] = nsp
			break
		}
	}
	e.scr = nsp
	e.sortScreens()
	nsp.clampCursor()
	nsp.scrollToCursor()
	e.setStatusMsg(nsp)
}

// fgNewScreen brings a background screen back as a new horizontal split.
func (e *Engine) fgNewScreen(name string) error {
	nsp := e.takeBg(name)
	if nsp == nil {
		return e.noBgError(name)
	}
	parent := e.scr
	if err := e.splitHoriz(nsp); err != nil {
		e.bg = append(e.bg, nsp) // hook it back on failure (nvi)
		return err
	}
	e.setStatusMsg(parent)
	e.setStatusMsg(nsp)
	return nil
}

func (e *Engine) noBgError(name string) error {
	if name == "" {
		return fmt.Errorf("There are no background screens")
	}
	return fmt.Errorf("There's no background screen editing a file named %s", name)
}

// exResize implements :resize [+-]rows (nvi vs_resize). A bare count sets the
// absolute text-row height; a signed count grows (+) or shrinks (-) the screen,
// taking rows from a vertically adjacent screen.
func (e *Engine) exResize(c *exCmd) error {
	n, adj, err := c.resizeArg()
	if err != nil {
		return err
	}
	return e.resizeScreen(n, adj)
}

// exVresize implements :vresize [+-]columns, which nvi does not have: :resize
// for the width of a screen that :vsplit made (D598).
func (e *Engine) exVresize(c *exCmd) error {
	n, adj, err := c.resizeArg()
	if err != nil {
		return err
	}
	return e.vresizeScreen(n, adj)
}

// resizeArg reads the count of :resize and :vresize (nvi's "c+" syntax).
func (c *exCmd) resizeArg() (int, resizeAdj, error) {
	arg := trimExBlanks(c.arg)
	if arg == "" {
		return 0, 0, c.usageError()
	}
	signed := arg[0] == '+' || arg[0] == '-'
	n, err := strconv.Atoi(strings.TrimPrefix(strings.TrimPrefix(arg, "+"), "-"))
	if errors.Is(err, strconv.ErrRange) {
		// nvi reads the count with nget_slong (ex/ex.c, the "c+"
		// syntax): "Address value overflow" (D030).
		return 0, 0, errAddrOverflow
	}
	if err != nil || n < 0 {
		return 0, 0, c.usageError()
	}
	if n == 0 {
		// The count of "c+" may not be zero (nvi ex.c, "083|Count may
		// not be zero").
		return 0, 0, errors.New("Count may not be zero")
	}
	switch {
	case !signed:
		return n, aSet, nil
	case arg[0] == '+':
		return n, aIncrease, nil
	default:
		return n, aDecrease, nil
	}
}

type resizeAdj int

const (
	aSet resizeAdj = iota
	aIncrease
	aDecrease
)

// resizeScreen changes the active screen's height by count text rows, taking the
// rows from (or giving them to) a vertically adjacent screen that shares its
// column span (nvi vs_resize). A_SET converts to the equivalent grow/shrink.
func (e *Engine) resizeScreen(count int, adj resizeAdj) error {
	s := e.scr
	if count == 0 {
		return nil
	}
	if adj == aSet {
		switch {
		case s.rows == count:
			return nil
		case s.rows > count:
			adj, count = aDecrease, s.rows-count
		default:
			adj, count = aIncrease, count-s.rows
		}
	}
	above, below := e.horizNeighbors(s)
	var grow, shrink *screen
	// The failures are M_BERR messages: in vi only the bell, unless
	// verbose is set.
	tooSmall := func() error {
		return e.berr(fmt.Sprintf("The screen can only shrink to %d rows", minScreenRows))
	}
	if adj == aIncrease {
		grow = s
		switch {
		case below != nil && below.rows >= minScreenRows+count:
			shrink = below
			below.roff += count
			below.rows -= count
			grow.rows += count
		case above == nil:
			return e.berr("The screen cannot grow")
		case above.rows < minScreenRows+count:
			return tooSmall()
		default:
			shrink = above
			above.rows -= count
			grow.roff -= count
			grow.rows += count
		}
	} else { // aDecrease
		if s.rows < minScreenRows+count {
			return tooSmall()
		}
		shrink = s
		switch {
		case above != nil:
			grow = above
			s.roff += count
			s.rows -= count
			above.rows += count
		case below != nil:
			grow = below
			s.rows -= count
			below.roff -= count
			below.rows += count
		default:
			return e.berr("The screen cannot shrink")
		}
	}
	for _, sc := range []*screen{grow, shrink} {
		sc.mapRows = sc.rows
		sc.minMapRows = sc.rows
		sc.defScroll = 0
		sc.clampCursor()
		sc.scrollToCursor()
		e.setStatusMsg(sc) // nvi sets SC_STATUS on both resized screens
	}
	return nil
}

// vresizeScreen changes the active screen's width by count columns, as
// resizeScreen changes its height: a screen that grows takes them from the
// right when there is room and else from the left, and one that shrinks gives
// them to the left if it can. It moves the whole divider, as dragging it does
// (DragDividerCols), so it also works beside a column of several screens.
func (e *Engine) vresizeScreen(count int, adj resizeAdj) error {
	s := e.scr
	if adj == aSet {
		switch {
		case s.cols == count:
			return nil
		case s.cols > count:
			adj, count = aDecrease, s.cols-count
		default:
			adj, count = aIncrease, count-s.cols
		}
	}
	// The screens on each side of the divider to the right of s, and of the
	// one to its left. At the edge of the display one side is empty.
	rightL, rightR := e.borderScreensCols(s, s.coff+s.cols)
	leftL, leftR := e.borderScreensCols(s, s.coff-1)
	fits := func(shrink []*screen) bool {
		for _, t := range shrink {
			if t.cols-minScreenCols < count {
				return false
			}
		}
		return true
	}
	useRight := len(rightR) > 0
	if adj == aIncrease {
		useRight = useRight && fits(rightR)
	} else if len(leftL) > 0 {
		useRight = false
	}
	left, right := leftL, leftR
	if useRight {
		left, right = rightL, rightR
	}
	if len(left) == 0 {
		if adj == aIncrease {
			return e.berr("The screen cannot grow")
		}
		return e.berr("The screen cannot shrink")
	}
	// The divider moves away from the screen that grows.
	shrink, delta := right, count
	if useRight != (adj == aIncrease) {
		shrink, delta = left, -count
	}
	if !fits(shrink) {
		return e.berr(fmt.Sprintf("The screen can only shrink to %d columns", minScreenCols))
	}
	moveDividerCols(left, right, delta)
	for _, t := range e.screens {
		if slices.Contains(left, t) || slices.Contains(right, t) {
			e.setStatusMsg(t)
		}
	}
	return nil
}

// minScreenRows mirrors nvi's MINIMUM_SCREEN_ROWS.
const minScreenRows = 1

// exDisplay implements :display b[uffers] | s[creens] (nvi ex_display.c). Only
// the screens list is presented as a screen overlay; buffers fall back to the
// cut-buffer display.
func (e *Engine) exDisplay(c *exCmd) error {
	const usage = "Usage: display b[uffers] | c[onnections] | s[creens] | t[ags]"
	arg := trimExBlanks(c.arg)
	switch {
	case arg == "":
		return fmt.Errorf("%s", usage)
	case strings.HasPrefix("screens", arg):
		return e.displayScreens()
	case strings.HasPrefix("buffers", arg):
		return e.displayBuffers()
	case strings.HasPrefix("connections", arg):
		return e.cscopeDisplay()
	case strings.HasPrefix("tags", arg):
		return e.displayTags()
	default:
		return fmt.Errorf("%s", usage)
	}
}

// displayTags implements :display t[ags] (nvi ex_tag_display): nvi's tag
// queue, newest first, numbered from 1. Each entry is a tag group (a TAGQ):
// every match of the tag gets a line, the number and the tag searched for
// (or the cscope query) only on the first, and a '*' after the file name of
// the group's current match. The last entry is the starting location, with
// no tag. With 34 columns or fewer nvi says "Display too small.".
//
// govi keeps the location saved before each jump (tagStack[k]) with the
// group that was current there; the newest group is the screen's own. A
// match is named by its file, or by the file a later jump left while it was
// current (tagMatch.shown).
func (e *Engine) displayTags() error {
	s := e.scr
	n := len(s.tagStack)
	if n == 0 {
		s.msg, s.msgKind = tagStackEmptyMsg, MsgInfo
		return nil
	}
	cols := s.statusCols()
	if cols <= tagNameCols+4 {
		s.msg, s.msgKind = "Display too small.", MsgError
		return nil
	}
	var lines []string
	for k, num := n, 1; k >= 0; k, num = k-1, num+1 {
		var group []tagMatch
		var idx int
		var tag string
		switch {
		case k == n:
			group, idx, tag = s.tagMatches, s.tagMatchIdx, s.tagStack[n-1].tag
		case k > 0:
			group, idx, tag = s.tagStack[k].matches, s.tagStack[k].matchIdx, s.tagStack[k-1].tag
		default:
			// The starting location: nvi's placeholder TAGQ, one
			// entry naming its file.
			group = []tagMatch{{file: s.tagStack[0].file}}
		}
		for i, m := range group {
			file := m.file
			if m.shown != "" {
				file = m.shown
			}
			lines = append(lines, formatTagLine(num, i == 0, file, tag, i == idx, cols))
		}
	}
	e.showOutput(lines)
	return nil
}

// tagNameCols is the width nvi's :display tags gives a file name (L_NAME).
const tagNameCols = 30

// formatTagLine renders one :display tags row as nvi's ex_tag_display does:
// the entry number (first match of a group only), the file name right
// justified in 30 columns (a longer one cut to "..." and its last 26
// characters), a '*' for the current match, and on a group's first row the
// tag, when the screen has room for 25 columns after the name, cut to fit.
func formatTagLine(num int, first bool, file, tag string, current bool, cols int) string {
	const space, tagMin = 5, 20 // nvi L_SPACE, L_TAG
	var b strings.Builder
	if first {
		fmt.Fprintf(&b, "%2d ", num)
	} else {
		b.WriteString("   ")
	}
	if r := []rune(file); len(r) > tagNameCols {
		fmt.Fprintf(&b, "   ... %s", string(r[len(r)-(tagNameCols-4):]))
	} else {
		fmt.Fprintf(&b, "   %*s", tagNameCols, file)
	}
	if current {
		b.WriteByte('*')
	}
	if first && tag != "" && cols-tagNameCols >= tagMin+space {
		r := []rune(tag)
		if max := cols - (tagNameCols + space); len(r) > max {
			r = r[:max]
		}
		if current {
			b.WriteString("    ")
		} else {
			b.WriteString("     ")
		}
		b.WriteString(string(r))
	}
	return b.String()
}

// displayScreens lists the background screens (nvi ex_sdisplay): names separated
// by spaces, breaking to a new line before a name that would reach the screen
// width, with each over-long name wrapped to the terminal width.
func (e *Engine) displayScreens() error {
	if len(e.bg) == 0 {
		e.scr.msg, e.scr.msgKind = "No background screens to display", MsgInfo
		return nil
	}
	cols := e.scr.statusCols()
	var sb strings.Builder
	col, sep := 0, 0
	for cnt, s := range e.bg {
		name := s.name
		if name == "" {
			name = "[No file]"
		}
		ln := len(name) + sep
		col += ln
		if col >= cols-1 {
			col, sep = ln, 0
			sb.WriteByte('\n')
		} else if cnt != 0 {
			sep = 1
			sb.WriteByte(' ')
		}
		sb.WriteString(name)
	}
	var lines []string
	for _, ln := range strings.Split(sb.String(), "\n") {
		lines = append(lines, wrapToWidth(ln, cols)...)
	}
	e.showOutput(lines)
	return nil
}

// wrapToWidth splits s into chunks of at most width columns (terminal wrap),
// returning a single empty line for an empty string.
func wrapToWidth(s string, width int) []string {
	if width < 1 {
		width = 1
	}
	r := []rune(s)
	if len(r) == 0 {
		return []string{""}
	}
	var out []string
	for len(r) > width {
		out = append(out, string(r[:width]))
		r = r[width:]
	}
	return append(out, string(r))
}

// displayBuffers implements :display b[uffers] (nvi ex_display.c bdisplay):
// the named buffers, then the numbered ones, each in the order of nvi's cut
// buffer list (the most recently created first), and last the default
// buffer, the text of the latest cut. Each buffer is a header line
// ("********** a (line mode)") and its text, a control character shown as
// ^X (db, KEY_NAME). An empty buffer is skipped; the default buffer is shown
// once anything was cut.
func (e *Engine) displayBuffers() error {
	regs := e.scr.regs
	order := regs.Order()
	def := regs.Get(0)
	if len(order) == 0 && def.Empty() {
		e.scr.msg, e.scr.msgKind = "No cut buffers to display", MsgInfo
		return nil
	}
	var lines []string
	isDigit := func(r rune) bool { return r >= '0' && r <= '9' }
	for _, digits := range []bool{false, true} {
		for _, name := range order {
			if isDigit(name) != digits {
				continue
			}
			if t := regs.Get(name); !t.Empty() {
				lines = appendBufferDisplay(lines, bufferDisplayName(name), t)
			}
		}
	}
	if !def.Empty() {
		lines = appendBufferDisplay(lines, "default buffer", def)
	}
	e.showOutput(lines)
	return nil
}

// bufferDisplayName is how :display buffers names buffer r (nvi KEY_NAME).
func bufferDisplayName(r rune) string {
	if r == register.NulName {
		return "^@"
	}
	return exCharName(r)
}

// appendBufferDisplay adds one buffer to a :display buffers listing (nvi db).
func appendBufferDisplay(lines []string, name string, t register.Text) []string {
	mode := " (character mode)"
	if t.Kind == register.LineWise {
		mode = " (line mode)"
	}
	lines = append(lines, "********** "+name+mode)
	for _, ln := range t.Lines {
		var b strings.Builder
		for _, r := range ln.Unpack() {
			b.WriteString(exCharName(r))
		}
		lines = append(lines, b.String())
	}
	return lines
}
