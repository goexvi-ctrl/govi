package buffer

import (
	"fmt"
	"io"
	"math/rand/v2"
	"os"
)

// Paged is a LineStore for arbitrarily large files. Unedited content stays on
// disk in the original (read on demand); edits append whole lines to an
// in-memory add buffer. The current line ordering is held as a balanced tree
// (a treap) of spans, where each span is a contiguous run of lines drawn from
// one source. Positional access, insert, and delete are O(log n) in the number
// of spans, and memory is bounded by the sparse original index plus the edited
// lines -- never the whole file.
//
// This is the large-file counterpart to Mem and replaces nvi's recno DB paging.
type Paged struct {
	orig *original
	// add holds every line written by Set/Insert. It only grows, so span
	// indices into it stay valid forever. Each index is referenced by at most
	// one span: a stored line gets a new slot, in a span of its own or at the
	// end of one that ran up to it (growLast), split divides a span's slots
	// between its parts, and nothing copies a span. So when a line comes from
	// add, its slot is private to that line, and Set may point the slot at a
	// new Image (and Delete may clear it) without affecting any other line.
	// Undo can put an original line back into a slot; its Image then names
	// that line instead of holding text.
	add Chunks[Image]

	// pk makes the Images of the lines written to the store, and cut those Own
	// makes for the registers. An Image keeps all of its chunk, so the two must
	// not share one: a :g/x/d cuts each line into the default buffer, where the
	// next one replaces it, and undo keeps what the store gave it for each.
	// For the same reason a line is not packed by pk before something wants to
	// keep it (hot): the text it had for a moment would stay with it.
	pk, cut Packer

	// hot is the line changed last, kept as runes: typing in a long line, or a
	// :g with several commands for each line, would otherwise pack all of it
	// for every change. slot is its index in add (-1: none). dirty means that
	// add[slot] is out of date and runes is the line. runes may have spare
	// capacity, which Extend grows into; View clips what it hands out, so the
	// runes past its length have never been visible outside the store. seen
	// means that View has handed out runes: Set may write over it only if not.
	hot struct {
		slot  int64
		runes []rune
		dirty bool
		seen  bool
	}

	root *node

	// rerr is the first failure to read the original since TakeReadErr.
	rerr *ReadError
}

// span is a run of `count` consecutive lines from one source. When fromAdd is
// true the lines are add[start : start+count]; otherwise they are original
// lines start : start+count.
type span struct {
	fromAdd bool
	start   int64
	count   int64
}

func (s span) splitAt(d int64) (span, span) {
	return span{s.fromAdd, s.start, d}, span{s.fromAdd, s.start + d, s.count - d}
}

// node is a span in the tree, its fields laid out so that a node takes 48
// bytes: a :g/x/d makes one for every run of lines it leaves.
type node struct {
	start, count int64
	lcount       int64 // total lines in this subtree
	left, right  *node
	prio         uint32
	fromAdd      bool
}

func (n *node) sp() span { return span{n.fromAdd, n.start, n.count} }

func lc(n *node) int64 {
	if n == nil {
		return 0
	}
	return n.lcount
}

func update(n *node) {
	if n != nil {
		n.lcount = n.count + lc(n.left) + lc(n.right)
	}
}

func newNode(sp span) *node {
	return &node{start: sp.start, count: sp.count, lcount: sp.count, prio: rand.Uint32(), fromAdd: sp.fromAdd}
}

// split divides t into a (first k lines) and b (the rest).
func split(t *node, k int64) (a, b *node) {
	if t == nil {
		return nil, nil
	}
	ls := lc(t.left)
	switch {
	case k <= ls:
		la, lb := split(t.left, k)
		t.left = nil
		update(t)
		return la, merge(lb, t)
	case k >= ls+t.count:
		ra, rb := split(t.right, k-ls-t.count)
		t.right = nil
		update(t)
		return merge(t, ra), rb
	default:
		// Split falls inside this node's span.
		within := k - ls
		lsp, rsp := t.sp().splitAt(within)
		// The parts are new nodes with priorities of their own, so they are
		// merged in, here and in the callers: hung over t's children as
		// they are they would break the heap order that keeps the tree
		// shallow.
		return merge(t.left, newNode(lsp)), merge(newNode(rsp), t.right)
	}
}

// merge concatenates a (whose lines precede b's) into one treap.
func merge(a, b *node) *node {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	case a.prio > b.prio:
		a.right = merge(a.right, b)
		update(a)
		return a
	default:
		b.left = merge(a, b.left)
		update(b)
		return b
	}
}

// locate returns the span and the 0-based offset within it for 0-based line k.
func locate(t *node, k int64) (span, int64) {
	for {
		ls := lc(t.left)
		if k < ls {
			t = t.left
			continue
		}
		if k < ls+t.count {
			return t.sp(), k - ls
		}
		k -= ls + t.count
		t = t.right
	}
}

// NewPagedBytes builds a paged store over the given file bytes (held in memory).
// Useful for tests and small originals.
func NewPagedBytes(b []byte) *Paged {
	p, _ := newPaged(bytesAt(b), nil) // reading a byte slice cannot fail
	return p
}

// NewPagedFile builds a paged store over the file at path without reading the
// whole file into memory. The store reads from a private snapshot of the file
// taken now (openSnapshot), so the buffer never changes when the file does;
// tmpDirs are the directories, in order of preference, where the snapshot may
// be made. The returned io.Closer releases the snapshot and must be called when
// the store is no longer used. fi describes the file as it was when the
// snapshot was taken (for nvi's "file modified more recently" test).
func NewPagedFile(path string, tmpDirs ...string) (p *Paged, c io.Closer, fi os.FileInfo, err error) {
	snap, err := openSnapshot(path, tmpDirs)
	if err != nil {
		return nil, nil, nil, err
	}
	return pagedOver(snap.orig), snap.closer, snap.fi, nil
}

func newPaged(src sourceAt, tee io.Writer) (*Paged, error) {
	o, err := newOriginal(src, tee)
	if err != nil {
		return nil, err
	}
	return pagedOver(o), nil
}

// pagedOver is a store showing every line of o, unedited.
func pagedOver(o *original) *Paged {
	p := &Paged{orig: o, root: rootFor(o)}
	p.hot.slot = -1
	return p
}

// New returns an empty store for a buffer that is not made from a file.
func New() *Paged { return NewPagedBytes(nil) }

// NewFromLines returns a store holding the given lines.
func NewFromLines(lines [][]rune) *Paged {
	p := New()
	for _, line := range lines {
		p.root = p.addAfter(p.root, p.pk.Pack(line))
	}
	return p
}

// NoEOL reports whether the file the store was made from has text after its
// last newline: vi's "incomplete last line".
func (p *Paged) NoEOL() bool { return p.orig.nlines > 0 && !p.orig.lastHasNewline }

// rootFor is the tree of a store showing every line of o, unedited.
func rootFor(o *original) *node {
	if o.nlines == 0 {
		return nil
	}
	return newNode(span{fromAdd: false, start: 0, count: o.nlines})
}

// ReadError is a failure to read a line of the file a store was made from:
// the store returns it from Get and View, and keeps the first one for
// TakeReadErr, so the editor can say so (nvi db_err, common/vi_db1.c:
// "Error: unable to retrieve line %lu") instead of showing an empty line.
type ReadError struct {
	Line int64 // the buffer line being read
	Err  error
}

func (e *ReadError) Error() string {
	return fmt.Sprintf("unable to retrieve line %d: %v", e.Line, e.Err)
}

func (e *ReadError) Unwrap() error { return e.Err }

// TakeReadErr returns the first read error since the last call, and clears it.
func (p *Paged) TakeReadErr() *ReadError {
	e := p.rerr
	p.rerr = nil
	return e
}

// origView reads original line oln for buffer line lno, recording a failure.
func (p *Paged) origView(lno, oln int64) ([]rune, error) {
	r, err := p.orig.view(oln)
	if err != nil && err != ErrNoSuchLine {
		return nil, p.readError(lno, err)
	}
	return r, err
}

// readError is the failure err to read line lno, noted for TakeReadErr.
func (p *Paged) readError(lno int64, err error) error {
	re := &ReadError{Line: lno, Err: err}
	if p.rerr == nil {
		p.rerr = re
	}
	return re
}

// addAfter stores im in the add buffer and returns left with that line after
// its last.
func (p *Paged) addAfter(left *node, im Image) *node {
	slot := int64(p.add.Len())
	p.add.Append(im)
	if growLast(left, slot) {
		return left
	}
	return merge(left, newNode(span{fromAdd: true, start: slot, count: 1}))
}

// growLast adds the add buffer's line slot to the last span of t, when that
// span holds the slots just before it. Lines stored one after another, by a
// put or a substitution of many lines, then share one node.
func growLast(t *node, slot int64) bool {
	if t == nil {
		return false
	}
	last := t
	for last.right != nil {
		last = last.right
	}
	if !last.fromAdd || last.start+last.count != slot {
		return false
	}
	last.count++
	for n := t; n != nil; n = n.right {
		n.lcount++
	}
	return true
}

func (p *Paged) Lines() int64 { return lc(p.root) }

func (p *Paged) Get(lno int64) ([]rune, error) {
	// A private copy: the caller may modify it, and the slice View returns
	// must not change.
	r, err := p.View(lno)
	if err != nil {
		return nil, err
	}
	return cloneRunes(r), nil
}

// View returns the line without copying it (see LineStore.View): the cached
// decode of an unedited or an edited line, or the hot line's runes. None of
// them is ever modified.
func (p *Paged) View(lno int64) ([]rune, error) {
	if lno < 1 || lno > p.Lines() {
		return nil, ErrNoSuchLine
	}
	sp, off := locate(p.root, lno-1)
	at := sp.start + off
	if sp.fromAdd {
		if at == p.hot.slot {
			p.hot.seen = true
			return clip(p.hot.runes), nil
		}
		oln, ok := p.slot(at).original()
		if !ok {
			return clip(p.slotRunes(at)), nil
		}
		at = oln
	}
	r, err := p.origView(lno, at)
	return clip(r), err
}

// slotRunes returns the runes of an add slot that holds its own text. They
// are kept in the cache of decoded lines, under a key no original line has.
func (p *Paged) slotRunes(slot int64) []rune {
	if r, ok := p.orig.cache.get(slotKey(slot)); ok {
		return r
	}
	im := p.slot(slot)
	r := p.orig.cache.slab.room(im.Len())
	im.unpackInto(r)
	p.orig.cache.put(slotKey(slot), r)
	return r
}

// slot is the content of an add slot.
func (p *Paged) slot(slot int64) *Image { return p.add.At(int(slot)) }

func slotKey(slot int64) int64 { return -1 - slot }

// Image returns the content of line lno without reading the file.
func (p *Paged) Image(lno int64) Image {
	if lno < 1 || lno > p.Lines() {
		return Image{}
	}
	sp, off := locate(p.root, lno-1)
	at := sp.start + off
	if !sp.fromAdd {
		return p.pk.line(at)
	}
	if at == p.hot.slot {
		p.packHot()
	}
	return *p.slot(at)
}

// Own returns the content of line lno as an Image holding its own text. An
// unedited line is read from the file without going through the cache. One
// that Set has just changed is packed apart from the store, which does so
// itself when it needs to: it may be changed again.
func (p *Paged) Own(lno int64) (Image, error) {
	if lno < 1 || lno > p.Lines() {
		return Image{}, nil
	}
	sp, off := locate(p.root, lno-1)
	oln := sp.start + off
	if sp.fromAdd {
		if oln == p.hot.slot && p.hot.dirty {
			return p.cut.Pack(p.hot.runes), nil
		}
		im, ok := *p.slot(oln), false
		if oln, ok = im.original(); !ok {
			return im, nil
		}
	}
	im, err := p.orig.image(&p.cut, oln)
	if err != nil {
		return Image{}, p.readError(lno, err)
	}
	return im, nil
}

func (p *Paged) Runes(im Image) ([]rune, error) {
	if oln, ok := im.original(); ok {
		r, err := p.origView(oln+1, oln)
		return clip(r), err
	}
	return im.Unpack(), nil
}

// packHot brings the hot line's slot up to date.
func (p *Paged) packHot() {
	if p.hot.dirty {
		*p.slot(p.hot.slot) = p.pk.Pack(p.hot.runes)
		p.hot.dirty = false
	}
}

// setHot makes slot the hot line, holding runes, which the store now owns. The
// caller sets seen, unless runes is a part of the array hot.runes has.
func (p *Paged) setHot(slot int64, runes []rune) {
	if slot != p.hot.slot {
		p.packHot()
		p.orig.cache.drop(slotKey(slot))
	}
	p.hot.slot, p.hot.runes, p.hot.dirty = slot, runes, true
	*p.slot(slot) = Image{}
}

// setSlot replaces the content of an add slot.
func (p *Paged) setSlot(slot int64, im Image) {
	if slot == p.hot.slot {
		p.hot.slot, p.hot.runes, p.hot.dirty = -1, nil, false
	} else {
		p.orig.cache.drop(slotKey(slot))
	}
	*p.slot(slot) = im
}

// ownSlot returns the add slot of line lno. An original line has none: it is
// split out of its span and replaced by an add-buffer span with a new slot.
func (p *Paged) ownSlot(lno int64) int64 {
	if sp, off := locate(p.root, lno-1); sp.fromAdd {
		return sp.start + off
	}
	slot := int64(p.add.Len())
	left, rest := split(p.root, lno-1)
	_, right := split(rest, 1) // drop the old single line
	p.root = merge(p.addAfter(left, Image{}), right)
	return slot
}

// Set replaces line lno. An edited line keeps its slot (see Paged), so there
// is no tree surgery, and the superseded content is no longer referenced by
// the store. Repeated edits of one line (typing in insert mode) therefore
// keep one stored copy, not one per edit.
func (p *Paged) Set(lno int64, line []rune) {
	if lno < 1 || lno > p.Lines() {
		return
	}
	slot := p.ownSlot(lno)
	if slot != p.hot.slot {
		p.packHot() // before its runes are written over
	}
	// A command that changes many lines needs one array for them all, unless
	// it is much too long for this one.
	if c := cap(p.hot.runes); p.hot.seen || c < len(line) || c > max(4*len(line), slabRunes) {
		p.hot.runes = make([]rune, len(line))
	}
	r := p.hot.runes[:len(line)]
	copy(r, line)
	p.setHot(slot, r)
	p.hot.seen = false
}

func (p *Paged) SetImage(lno int64, im Image) {
	if lno < 1 || lno > p.Lines() {
		return
	}
	p.setSlot(p.ownSlot(lno), im)
}

// Extend appends suffix to line lno. The hot line grows in its own backing
// array: hot.runes is the only full-capacity reference to it (everything
// handed out is clipped to the length at the time), so runes past its length
// have never been seen and appending there cannot change any slice handed out
// earlier. append's geometric growth makes a run of single-rune extensions
// amortized O(1) each. Any other line becomes the hot line first.
func (p *Paged) Extend(lno int64, suffix []rune) {
	if lno < 1 || lno > p.Lines() {
		return
	}
	if sp, off := locate(p.root, lno-1); sp.fromAdd && sp.start+off == p.hot.slot {
		p.setHot(p.hot.slot, append(p.hot.runes, suffix...))
		return
	}
	cur, err := p.View(lno)
	if err != nil {
		return
	}
	line := make([]rune, 0, len(cur)+len(suffix))
	line = append(append(line, cur...), suffix...)
	p.setHot(p.ownSlot(lno), line)
	p.hot.seen = false
}

func (p *Paged) Insert(lno int64, line []rune) { p.InsertImage(lno, p.pk.Pack(line)) }

func (p *Paged) InsertImage(lno int64, im Image) {
	k := min(max(lno-1, 0), p.Lines())
	left, right := split(p.root, k)
	p.root = merge(p.addAfter(left, im), right)
}

func (p *Paged) Append(lno int64, line []rune) { p.Insert(lno+1, line) }

func (p *Paged) Delete(lno int64) {
	if lno < 1 || lno > p.Lines() {
		return
	}
	// The deleted line's add slot (if any) is referenced by no other span, so
	// drop the store's reference to its content. An undo re-inserts the line
	// into a fresh slot.
	if sp, off := locate(p.root, lno-1); sp.fromAdd {
		p.setSlot(sp.start+off, Image{})
	}
	left, rest := split(p.root, lno-1)
	_, right := split(rest, 1)
	p.root = merge(left, right)
}
