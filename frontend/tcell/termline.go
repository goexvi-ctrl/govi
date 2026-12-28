package tcell

import (
	"bytes"
	"io"
	"time"
	"unicode/utf8"

	tc "github.com/gdamore/tcell/v2"

	"govi/engine"
)

// readTermKey reads one key from r, a terminal in raw mode: one byte, or the
// whole of a UTF-8 character. A key that sends several bytes (an arrow key)
// gives its first byte; the rest stay unread, for the editor to take as
// keys, as nvi's vs_wait takes one character.
func readTermKey(r io.Reader) (rune, error) {
	var b [utf8.UTFMax]byte
	if _, err := io.ReadFull(r, b[:1]); err != nil {
		return 0, err
	}
	n := utf8SeqLen(b[0])
	if n <= 1 {
		return rune(b[0]), nil
	}
	if _, err := io.ReadFull(r, b[1:n]); err != nil {
		return rune(b[0]), nil
	}
	c, _ := utf8.DecodeRune(b[:n])
	return c, nil
}

// utf8SeqLen is the length of the UTF-8 sequence lead byte b starts, or 1.
func utf8SeqLen(b byte) int {
	switch {
	case b&0xe0 == 0xc0:
		return 2
	case b&0xf0 == 0xe0:
		return 3
	case b&0xf8 == 0xf0:
		return 4
	}
	return 1
}

// readTermLine reads the ex command typed after ':' at the continue prompt
// of a :! run on the terminal, from r in raw mode, echoing it to w (nvi
// reads it on its colon line). The ":" is already written. It edits as the
// colon line does: <BS>/<DEL> erase a character, and past the ":" cancel
// the line; ^W erases a word, ^U the line; ^V quotes the next key; ^C
// interrupts; <CR>, <NL> and <Esc> end the line (nvi runs the colon line at
// an <Esc>), leaving the cursor at its end. A control character echoes as
// ^X.
func readTermLine(r io.Reader, w io.Writer) (string, engine.TermLineEnd, error) {
	var line []byte
	var widths []int // display width of each character in line
	var sizes []int  // its length in bytes
	erase := func() {
		n := len(widths) - 1
		if widths[n] == 0 && n > 0 {
			// A combining mark was drawn on the previous character.
			// Rub that character out and write it again without the mark.
			for range widths[n-1] {
				io.WriteString(w, "\b \b")
			}
			line = line[:len(line)-sizes[n]]
			widths, sizes = widths[:n], sizes[:n]
			w.Write(line[len(line)-sizes[n-1]:])
			return
		}
		for range widths[n] {
			io.WriteString(w, "\b \b")
		}
		line = line[:len(line)-sizes[n]]
		widths, sizes = widths[:n], sizes[:n]
	}
	add := func(ch []byte) {
		line = append(line, ch...)
		sizes = append(sizes, len(ch))
		if len(ch) == 1 && (ch[0] < 0x20 || ch[0] == 0x7f) {
			widths = append(widths, 2)
			w.Write([]byte{'^', ch[0] ^ 0x40})
			return
		}
		cw := 1
		if c, _ := utf8.DecodeRune(ch); c != utf8.RuneError {
			if name := engine.KeyName(c); name != string(c) {
				// A C1 control character echoes as \xNN, as on the
				// colon line.
				widths = append(widths, len(name))
				io.WriteString(w, name)
				return
			}
			cw = engine.GlyphWidth(c)
		}
		widths = append(widths, cw)
		w.Write(ch)
	}
	readChar := func() ([]byte, error) {
		var b [utf8.UTFMax]byte
		if _, err := io.ReadFull(r, b[:1]); err != nil {
			return nil, err
		}
		n := utf8SeqLen(b[0])
		if n > 1 {
			if _, err := io.ReadFull(r, b[1:n]); err != nil {
				return b[:1], nil
			}
		}
		return append([]byte(nil), b[:n]...), nil
	}
	for {
		ch, err := readChar()
		if err != nil {
			return string(line), engine.TermLineCancel, err
		}
		switch ch[0] {
		case '\r', '\n', 0x1b:
			if len(line) == 0 {
				io.WriteString(w, "\r")
				return "", engine.TermLineEmpty, nil
			}
			// The engine ends the line when something follows it.
			return string(line), engine.TermLineEnter, nil
		case 0x03: // ^C
			io.WriteString(w, "\r\n")
			return string(line), engine.TermLineInterrupt, nil
		case 0x08, 0x7f: // <BS>, <DEL>
			if len(line) == 0 {
				io.WriteString(w, "\r\x1b[K")
				return "", engine.TermLineCancel, nil
			}
			erase()
		case 0x15: // ^U
			for len(widths) > 0 {
				erase()
			}
		case 0x17: // ^W: the blanks before the cursor, then the word
			for len(line) > 0 && isBlankByte(line[len(line)-1]) {
				erase()
			}
			for len(line) > 0 && !isBlankByte(line[len(line)-1]) {
				erase()
			}
		case 0x16: // ^V
			q, err := readChar()
			if err != nil {
				return string(line), engine.TermLineCancel, err
			}
			add(q)
		default:
			add(ch)
		}
	}
}

func isBlankByte(b byte) bool { return b == ' ' || b == '\t' }

// termInput is what the continue prompt and the ':' line of a :! run on the
// terminal read, in the order nvi's input queue gives it: the keys the
// editor has queued (queued: a map's expansion, an @ buffer), then the
// events the frontend read before it left the screen, then the terminal
// (tty, read a byte at a time so nothing past the key is taken).
type termInput struct {
	f      *Frontend
	queued func() (rune, bool)
	tty    io.Reader
	buf    []byte
}

func (in *termInput) Read(p []byte) (int, error) {
	if len(in.buf) == 0 {
		if r, ok := in.next(); ok {
			in.buf = utf8.AppendRune(nil, r)
		} else if b, ok := in.f.readAheadBytes(); ok {
			in.buf = b
		} else {
			return in.tty.Read(p[:1])
		}
	}
	n := copy(p, in.buf)
	in.buf = in.buf[n:]
	return n, nil
}

func (in *termInput) next() (rune, bool) {
	if in.queued == nil {
		return 0, false
	}
	return in.queued()
}

// done gives back to the editor what is left of an event the prompt took
// only the start of ("<Esc>x" read as one Alt-x event): it is handled
// next, as keys.
func (in *termInput) done() {
	if len(in.buf) == 0 {
		return
	}
	var evs []tc.Event
	for b := in.buf; len(b) > 0; {
		r, n := utf8.DecodeRune(b)
		b = b[n:]
		if r < 0x20 || r == 0x7f {
			evs = append(evs, tc.NewEventKey(tc.Key(r), r, tc.ModNone))
		} else {
			evs = append(evs, tc.NewEventKey(tc.KeyRune, r, tc.ModNone))
		}
	}
	in.buf = nil
	f := in.f
	f.batch = append(evs, f.batch[f.batchPos:]...)
	f.batchPos = 0
}

// takeExTypeahead is captureExTypeahead for a signal that entered ex mode
// rather than a key (D515). The raw reader is blocked in its read, and
// Suspend stops the scanner before that read's bytes become events, so
// the line is dropped. Drain wakes the read while the scanner is still
// running; whatever it already has is kept for the ex line. Bytes that
// arrive after the reader has stopped stay in the tty for the cooked
// read. The prompt is not on screen yet.
func (f *Frontend) takeExTypeahead(events <-chan []tc.Event) {
	if tty, ok := f.scr.Tty(); ok && tty != nil {
		_ = tty.Drain()
	}
	var buf []byte
	take := func(batch []tc.Event) {
		for _, ev := range batch {
			if b := eventBytes(ev); b != nil {
				buf = append(buf, b...)
			}
		}
	}
	timer := time.NewTimer(40 * time.Millisecond)
	defer timer.Stop()
	for {
		select {
		case batch, ok := <-events:
			if !ok || batch == nil {
				f.exAhead = append(f.exAhead, buf...)
				return
			}
			take(batch)
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(15 * time.Millisecond)
		case <-timer.C:
			for {
				select {
				case batch, ok := <-events:
					if !ok || batch == nil {
						f.exAhead = append(f.exAhead, buf...)
						return
					}
					take(batch)
				default:
					f.exAhead = append(f.exAhead, buf...)
					return
				}
			}
		}
	}
}

// captureExTypeahead drains the keys already read past the one that entered
// ex mode (the rest of this burst, then anything queued on the events
// channel) into exAhead. runExMode replays them as typed-ahead lines (D482).
// It runs while the event goroutine is still alive.
func (f *Frontend) captureExTypeahead() {
	var buf []byte
	for {
		b, ok := f.readAheadBytes()
		if !ok {
			break
		}
		buf = append(buf, b...)
	}
	if len(buf) > 0 {
		f.exAhead = append(f.exAhead, buf...)
	}
	f.batch, f.batchPos = nil, 0
}

// popAheadLine takes one finished line from keys typed ahead of Q. A line
// ends at CR or LF; CR LF is one break. ok is false when b is empty or the
// line is not finished yet (that tail stays for the tty to complete).
func popAheadLine(b []byte) (line string, rest []byte, ok bool) {
	if len(b) == 0 {
		return "", nil, false
	}
	i := bytes.IndexAny(b, "\r\n")
	if i < 0 {
		return "", b, false
	}
	line = string(b[:i])
	rest = b[i+1:]
	if b[i] == '\r' && len(rest) > 0 && rest[0] == '\n' {
		rest = rest[1:]
	}
	return line, rest, true
}

// readAheadBytes takes the next key event the frontend read before a :!
// left the screen -- the rest of the burst being handled, then any queued
// on the events channel -- as the bytes the terminal sent for it. The tcell
// screen is suspended, so no more come once those are taken: a short wait
// lets the events already read reach the channel, and then aheadDone sends
// every later read to the terminal.
func (f *Frontend) readAheadBytes() ([]byte, bool) {
	for !f.aheadDone {
		for f.batchPos < len(f.batch) {
			ev := f.batch[f.batchPos]
			f.batchPos++
			if p, ok := ev.(*tc.EventPaste); ok {
				f.pasting = p.Start()
			}
			if b := eventBytes(ev); b != nil {
				return b, true
			}
		}
		if f.events == nil {
			break
		}
		select {
		case b, ok := <-f.events:
			if !ok || b == nil {
				f.aheadDone = true
				return nil, false
			}
			f.batch = append(f.batch[:f.batchPos], b...)
		case <-time.After(20 * time.Millisecond):
			f.aheadDone = true
		}
	}
	return nil, false
}

// eventBytes is what the terminal sent for a key event, as far as the
// continue prompt and the ':' line need it; nil for another event. A key
// with a sequence of its own (an arrow) gives its <Esc>.
func eventBytes(ev tc.Event) []byte {
	k, ok := ev.(*tc.EventKey)
	if !ok {
		return nil
	}
	var b []byte
	if k.Modifiers()&tc.ModAlt != 0 {
		b = append(b, 0x1b)
	}
	switch key := k.Key(); {
	case key == tc.KeyRune && k.Modifiers()&tc.ModCtrl != 0 && k.Rune() >= '@' && k.Rune() < 0x80:
		b = append(b, byte(k.Rune())&0x1f)
	case key == tc.KeyRune:
		b = utf8.AppendRune(b, pasteChar(k.Rune()))
	case key == tc.KeyCtrlJ:
		// tcell reports a line feed as Ctrl-J (key code 74), not KeyLF.
		// In ex that byte ends the line (D482). The default below would
		// turn it into an Escape.
		b = append(b, '\n')
	case key < 0x20 || key == 0x7f:
		b = append(b, byte(key))
	default:
		b = append(b, 0x1b)
	}
	return b
}
