// Package register implements vi's cut buffers (registers): the unnamed
// register, the named registers, and the numbered delete registers 1-9. It
// corresponds to nvi's CB/cut machinery (common/cut.c, put.c). As in nvi
// (vi.ref: "any character without another meaning in the position where a
// buffer name is expected"), every character names a buffer: a-z, but also
// '"', '%', a blank or a control character. An upper-case letter names the
// lower-case buffer and appends to it (common/cut.h CBNAME, cut.c). Text is stored linewise or characterwise so puts can
// reproduce vi's p/P behavior exactly.
package register

import (
	"maps"
	"slices"
	"sync"
	"sync/atomic"

	"govi/engine/buffer"
)

// Kind distinguishes a linewise register (whole lines, put above/below) from a
// characterwise one (inline text, put before/after the cursor).
type Kind int

const (
	CharWise Kind = iota
	LineWise
)

// Text is register contents. Lines holds the text split on newlines: for a
// linewise register these are whole buffer lines; for a characterwise register
// Lines[0] is the text after the start column and Lines[len-1] the text before
// the end column, with any full lines between.
//
// The lines hold their own text (buffer.LineStore.Own): a register outlives
// the buffer it was cut from. The list is never modified, only replaced, so
// registers share it.
type Text struct {
	Kind  Kind
	Lines []buffer.Image
}

// Chars returns characterwise text.
func Chars(lines ...[]rune) Text {
	t := Text{Kind: CharWise, Lines: make([]buffer.Image, len(lines))}
	for i, ln := range lines {
		t.Lines[i] = buffer.Pack(ln)
	}
	return t
}

// Empty reports whether the register holds nothing.
func (t Text) Empty() bool { return len(t.Lines) == 0 }

// Set is one editor's registers. Several editors can share theirs (Share):
// the tabs of a GoVi.app window do, as nvi's screens share those of their WIN.
// The tabs run on threads of their own, so a Set may be used from any thread,
// and may start or stop sharing while its editor runs a command.
type Set struct{ at atomic.Pointer[contents] }

// contents is what a Set, or several that share, hold.
type contents struct {
	mu       sync.Mutex // held inside the methods of Set only
	unnamed  Text
	named    map[rune]Text
	numbered [9]Text // index 0 == register "1"
	// order lists the buffers that exist, named and numbered, newest first:
	// nvi keeps its cut buffers on a list (cutq), adding a buffer at the
	// head when a cut first creates it, and :display buffers walks that
	// list. cb_rotate renames the numbered ones in place and drops "9".
	order []rune
}

// New returns an empty register set. The zero Set is one too.
func New() *Set { return &Set{} }

// load returns the contents of s, making them on first use.
func (s *Set) load() *contents {
	if c := s.at.Load(); c != nil {
		return c
	}
	s.at.CompareAndSwap(nil, &contents{named: make(map[rune]Text)})
	return s.at.Load()
}

// lock returns the contents of s, locked.
func (s *Set) lock() *contents {
	c := s.load()
	c.mu.Lock()
	return c
}

// Share makes s use the registers of with from now on: what either stores the
// other gets. What s held is dropped, unless another Set still shares it.
func (s *Set) Share(with *Set) { s.at.Store(with.load()) }

// Clone returns a new Set holding a copy of the registers of s.
func (s *Set) Clone() *Set {
	c := s.lock()
	defer c.mu.Unlock()
	n := &Set{}
	n.at.Store(&contents{
		unnamed:  c.unnamed, // a Text's lines are never changed in place
		named:    maps.Clone(c.named),
		numbered: c.numbered,
		order:    slices.Clone(c.order),
	})
	return n
}

// Get returns the contents of the register named name. name == 0 selects the
// unnamed register; '1'-'9' the numbered ones; any other character the named
// register of that name, an upper-case letter the lower-case one. '"' is a
// buffer name like any other, not the unnamed register (nvi CBNAME).
func (s *Set) Get(name rune) Text {
	c := s.lock()
	defer c.mu.Unlock()
	switch {
	case name == 0:
		return c.unnamed
	case name >= '1' && name <= '9':
		return c.numbered[name-'1']
	default:
		return c.named[Fold(name)]
	}
}

// NulName is the name of the buffer named by a NUL ("^@yy): 0 means no
// buffer at all.
const NulName rune = -1

// Fold is the buffer an upper-case name refers to: nvi's CBNAME folds
// ISUPPER names with TOLOWER. Only ASCII letters fold; nvi's
// isupper/tolower in the C locale leave other characters alone.
func Fold(name rune) rune {
	if name >= 'A' && name <= 'Z' {
		return name - 'A' + 'a'
	}
	return name
}

// Appends reports whether a cut into buffer name appends to it (nvi cut.c:
// an upper-case name).
func Appends(name rune) bool { return name != Fold(name) }

// StoreYank records a yank. With no name it goes to the unnamed register; with
// a name it goes there too (A-Z appends), leaving the numbered registers
// untouched (matching vi: yanks do not rotate the delete registers).
func (s *Set) StoreYank(name rune, t Text) {
	s.StoreCut(name, t, false)
}

// StoreCut records a cut the way nvi's cut() (common/cut.c) does. When
// numbered is set (nvi CUT_NUMREQ, or CUT_NUMOPT for a cut that is linewise
// or crosses a line), the numbered registers rotate and "1 gets the text,
// whether or not a buffer was named. A named buffer is replaced (nvi
// treats an explicitly named numeric buffer like any other), an upper-case
// one appended to. The unnamed register always holds just the cut text, not the
// whole of a buffer appended to. The set keeps t's list of lines.
func (s *Set) StoreCut(name rune, t Text, numbered bool) {
	c := s.lock()
	defer c.mu.Unlock()
	c.unnamed = t
	if numbered {
		copy(c.numbered[1:], c.numbered[:8]) // shift 1..8 -> 2..9 (cb_rotate)
		c.rotateOrder()
	}
	c.storeNamed(name, t)
	if name != 0 {
		c.noteBuffer(Fold(name))
	}
	if numbered {
		c.numbered[0] = t
		c.noteBuffer('1')
	}
}

// rotateOrder is cb_rotate's renaming on the buffer list: "1"-"8" become
// "2"-"9" where they stand, and the old "9" is dropped.
func (c *contents) rotateOrder() {
	out := c.order[:0]
	for _, r := range c.order {
		switch {
		case r == '9':
			continue
		case r >= '1' && r <= '8':
			r++
		}
		out = append(out, r)
	}
	c.order = out
}

// noteBuffer puts buffer name at the head of the buffer list unless it is
// there already (nvi cut: a new CB is inserted at the head of cutq).
func (c *contents) noteBuffer(name rune) {
	for _, r := range c.order {
		if r == name {
			return
		}
	}
	c.order = append([]rune{name}, c.order...)
}

// Order returns the names of the existing buffers, named and numbered, in
// nvi's cut buffer list order: the most recently created first. Upper-case
// names are folded; a buffer may be empty.
func (s *Set) Order() []rune {
	c := s.lock()
	defer c.mu.Unlock()
	return slices.Clone(c.order)
}

func (c *contents) storeNamed(name rune, t Text) {
	switch {
	case name == 0:
	case name >= '1' && name <= '9':
		c.numbered[name-'1'] = t
	case Appends(name):
		c.named[Fold(name)] = appendText(c.named[Fold(name)], t)
	default:
		c.named[name] = t
	}
}

// appendText adds b to a for an A-Z append. nvi (common/cut.c) keeps the
// buffer's text lines and adds b's lines after them, so appended text always
// starts a new line, even when both are characterwise; the result is linewise
// if either part is.
func appendText(a, b Text) Text {
	if a.Empty() {
		return b
	}
	if b.Empty() {
		return a
	}
	out := Text{Kind: a.Kind, Lines: slices.Concat(a.Lines, b.Lines)}
	if b.Kind == LineWise {
		out.Kind = LineWise
	}
	return out
}
