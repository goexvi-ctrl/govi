package tcell

import (
	"sync"
	"time"

	tc "github.com/gdamore/tcell/v2"

	"govi/engine"
)

// rawTty is the terminal tcell reads its input from: /dev/tty, opened when
// tcell first asks for it, as tcell's own default is. It keeps the bytes it
// reads (rawRec), so that a key typed after a ^V can go to the engine as
// the bytes the terminal sent rather than as the key tcell decoded them to.
// nvi's ^V quotes the next character, the <escape> of a cursor key's
// sequence, and the rest goes in as text: ":map Q ^V<Up>" maps Q to the
// four characters "^[[A" (D516). It also hides the control characters of a
// paste from tcell (pasteFilter).
type rawTty struct {
	once sync.Once
	tty  tc.Tty
	err  error
	rec  rawRec

	mu    sync.Mutex // for paste and out: Stop is not on the reading goroutine
	paste pasteFilter
	out   []byte        // filtered input not yet handed to tcell
	idle  time.Duration // how long Read has waited since the last input
}

func (r *rawTty) dev() (tc.Tty, error) {
	r.once.Do(func() { r.tty, r.err = tc.NewDevTty() })
	return r.tty, r.err
}

func (r *rawTty) Start() error {
	t, err := r.dev()
	if err != nil {
		return err
	}
	return t.Start()
}

// Stop ends a session on the terminal (suspend, ex mode, exit). Input read
// and not decoded is dropped with it, so what was recorded is forgotten. A
// paste cut off by it is over: the next session starts with its end.
func (r *rawTty) Stop() error {
	r.rec.reset()
	r.mu.Lock()
	r.out = r.paste.end(r.out)
	r.mu.Unlock()
	if r.tty == nil {
		return nil
	}
	return r.tty.Stop()
}

func (r *rawTty) Drain() error {
	if r.tty == nil {
		return nil
	}
	return r.tty.Drain()
}

func (r *rawTty) NotifyResize(cb func()) {
	if t, err := r.dev(); err == nil {
		t.NotifyResize(cb)
	}
}

func (r *rawTty) WindowSize() (tc.WindowSize, error) {
	t, err := r.dev()
	if err != nil {
		return tc.WindowSize{}, err
	}
	return t.WindowSize()
}

func (r *rawTty) Read(p []byte) (int, error) {
	t, err := r.dev()
	if err != nil {
		return 0, err
	}
	for {
		if n := r.take(p); n > 0 {
			return n, nil
		}
		start := time.Now()
		n, err := t.Read(p)
		r.idle += time.Since(start)
		if n <= 0 || err != nil {
			return n, err
		}
		r.filter(p[:n])
		// All of it may be held, as the possible end of a paste.
	}
}

// filter puts the input b through the paste filter into out.
func (r *rawTty) filter(b []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.paste.typed(b, r.idle) {
		r.out = r.paste.end(r.out)
	}
	r.idle = 0
	r.out = r.paste.feed(r.out, b)
}

// take moves what it can of out to p.
func (r *rawTty) take(p []byte) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := copy(p, r.out)
	r.out = r.out[:copy(r.out, r.out[n:])]
	if n > 0 {
		r.rec.add(p[:n])
	}
	return n
}

func (r *rawTty) Write(p []byte) (int, error) {
	t, err := r.dev()
	if err != nil {
		return 0, err
	}
	return t.Write(p)
}

func (r *rawTty) Close() error {
	if r.tty == nil {
		return nil
	}
	return r.tty.Close()
}

// rawRecMax bounds what rawRec keeps: the ^V and the key after it are read
// long before the bytes after them fill this.
const rawRecMax = 4096

// rawRec is the input bytes read from the terminal, with the ^V bytes in it
// matched one by one to the ^V key events tcell decodes from them, in order.
type rawRec struct {
	mu    sync.Mutex
	buf   []byte
	base  int64 // the offset of buf[0] in the input
	next  int64 // where to look for the byte of the next ^V event
	lastV int64 // the offset of the byte of the last ^V event; -1: none
}

func (r *rawRec) add(b []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.buf = append(r.buf, b...)
	if over := len(r.buf) - rawRecMax; over > 0 {
		r.buf = append(r.buf[:0], r.buf[over:]...)
		r.base += int64(over)
	}
}

func (r *rawRec) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.base += int64(len(r.buf))
	r.buf = r.buf[:0]
	r.next, r.lastV = r.base, -1
}

// noteCtrlV matches a ^V key event to the next 0x16 byte of the input.
func (r *rawRec) noteCtrlV() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastV = -1
	for i := max(r.next-r.base, 0); i < int64(len(r.buf)); i++ {
		if r.buf[i] == 0x16 {
			r.lastV = r.base + i
			r.next = r.lastV + 1
			return
		}
	}
}

// seqAfterV returns the escape sequence that follows the byte of the last
// ^V event, which tcell decoded to the key event after it, or nil.
func (r *rawRec) seqAfterV() []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.lastV < r.base {
		return nil
	}
	rest := r.buf[r.lastV-r.base+1:]
	n := escSeqLen(rest)
	if n == 0 {
		return nil
	}
	r.next = r.lastV + 1 + int64(n)
	r.lastV = -1
	return append([]byte(nil), rest[:n]...)
}

// escSeqLen is the length of the complete key sequence b starts with: an
// SS3 sequence (<escape> O and one character) or a CSI one (<escape> [,
// parameter and intermediate bytes, and a final byte, ECMA-48 5.4); 0 if b
// does not start with one.
func escSeqLen(b []byte) int {
	if len(b) < 3 || b[0] != 0x1b {
		return 0
	}
	switch b[1] {
	case 'O':
		if b[2] >= 0x20 && b[2] < 0x7f {
			return 3
		}
	case '[':
		for i := 2; i < len(b); i++ {
			switch c := b[i]; {
			case c >= 0x20 && c <= 0x3f:
			case c >= 0x40 && c <= 0x7e:
				return i + 1
			default:
				return 0
			}
		}
	}
	return 0
}

// quoteTracker notes, as tcell's events go by in the order it decoded
// them, which key came right after a ^V and what bytes it came from
// (quoteNote); handleEvent takes them back (quotedSeq).
type quoteTracker struct {
	rec   *rawRec
	prevV bool

	mu  sync.Mutex
	seq map[*tc.EventKey][]byte
}

// note looks at one tcell event in input order.
func (q *quoteTracker) note(ev tc.Event) {
	if q == nil || q.rec == nil {
		return
	}
	k, ok := ev.(*tc.EventKey)
	if !ok {
		q.prevV = false
		return
	}
	if k.Key() == tc.KeyCtrlV {
		q.rec.noteCtrlV()
		q.prevV = true
		return
	}
	prev := q.prevV
	q.prevV = false
	if !prev || !seqKey(k) {
		return
	}
	if s := q.rec.seqAfterV(); s != nil {
		q.mu.Lock()
		if q.seq == nil || len(q.seq) > 64 {
			q.seq = map[*tc.EventKey][]byte{}
		}
		q.seq[k] = s
		q.mu.Unlock()
	}
}

// quotedSeq returns, and forgets, the bytes noted for k.
func (q *quoteTracker) quotedSeq(k *tc.EventKey) []byte {
	if q == nil {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	s := q.seq[k]
	delete(q.seq, k)
	return s
}

// seqKey reports whether tcell decodes k from an escape sequence: a cursor,
// editing or function key.
func seqKey(k *tc.EventKey) bool {
	switch k.Key() {
	case tc.KeyUp, tc.KeyDown, tc.KeyLeft, tc.KeyRight, tc.KeyHome, tc.KeyEnd,
		tc.KeyPgUp, tc.KeyPgDn, tc.KeyInsert, tc.KeyDelete, tc.KeyBacktab:
		return true
	}
	return k.Key() >= tc.KeyF1 && k.Key() <= tc.KeyF64
}

// quotedKeys turns the bytes of a key sequence into the events nvi's text
// input sees after a ^V: the <escape>, which the ^V quotes, and the rest
// as ordinary characters.
func quotedKeys(seq []byte) []engine.KeyEvent {
	evs := []engine.KeyEvent{{Key: engine.KeyEscape}}
	for _, b := range seq[1:] {
		evs = append(evs, engine.KeyEvent{Rune: rune(b)})
	}
	return evs
}
