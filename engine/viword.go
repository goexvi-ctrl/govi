package engine

import "unicode"

// Character classes for word motions. A vi "word" is a maximal run of word
// runes (letters, digits, underscore) or a maximal run of other non-blank
// "punctuation" runes; a "WORD" (big) is any maximal run of non-blank runes.
const (
	clBlank = iota
	clWord
	clPunct
	clNL // a line boundary (the position just past a line's last rune)
)

func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func (s *screen) classAt(p Pos) int {
	ln := s.lineView(p.Line)
	if p.Col >= len(ln) {
		return clNL
	}
	// A combining mark has no column: it is part of the character before
	// it and has that character's class (D464, D474).
	r := ln[baseColLeft(ln, p.Col)]
	switch {
	case r == ' ' || r == '\t':
		return clBlank
	case isWordRune(r):
		return clWord
	default:
		return clPunct
	}
}

func (s *screen) classOf(p Pos, big bool) int {
	c := s.classAt(p)
	if big && c == clPunct {
		return clWord
	}
	return c
}

// stepFwd returns the next position one character forward, crossing line
// boundaries. Positions range over col in [0, lineLen]; col == lineLen is the
// boundary. A combining mark is not a stop: it goes with the character
// before it (D474).
func (s *screen) stepFwd(p Pos) (Pos, bool) {
	if p.Col < s.lineLen(p.Line) {
		col, _ := nextBase(s.lineView(p.Line), p.Col)
		return Pos{Line: p.Line, Col: col}, true
	}
	if p.Line < s.lineCount() {
		return Pos{Line: p.Line + 1, Col: 0}, true
	}
	return p, false
}

func (s *screen) stepBack(p Pos) (Pos, bool) {
	if p.Col > 0 {
		col := p.Col - 1
		if b, ok := prevBase(s.lineView(p.Line), p.Col); ok {
			col = b
		}
		return Pos{Line: p.Line, Col: col}, true
	}
	if p.Line > 1 {
		prev := p.Line - 1
		return Pos{Line: prev, Col: s.lineLen(prev)}, true
	}
	return p, false
}

func (e *Engine) wordForward(cur Pos, count int, big, _ bool) motion {
	p := cur
	for i := 0; i < count; i++ {
		p = e.wordForwardOnce(p, big)
	}
	return motion{to: p}
}

func (e *Engine) wordForwardOnce(p Pos, big bool) Pos {
	s := e.scr
	c := s.classOf(p, big)
	// Skip the rest of the current word/punct run.
	if c == clWord || c == clPunct {
		for {
			np, ok := s.stepFwd(p)
			if !ok {
				return p
			}
			if s.classOf(np, big) != c {
				p = np
				break
			}
			p = np
		}
	}
	// Skip blanks, line boundaries and empty lines: unlike an operator's
	// target, the w and W commands never stop on an empty line (nvi
	// vi/v_word.c fword eats them with cs_fblank).
	for {
		switch s.classOf(p, big) {
		case clBlank, clNL:
			np, ok := s.stepFwd(p)
			if !ok {
				return p
			}
			p = np
		default:
			return p
		}
	}
}

func (e *Engine) wordBack(cur Pos, count int, big bool) motion {
	p := cur
	for i := 0; i < count; i++ {
		p = e.wordBackOnce(p, big)
	}
	return motion{to: p}
}

func (e *Engine) wordBackOnce(p Pos, big bool) Pos {
	s := e.scr
	np, ok := s.stepBack(p)
	if !ok {
		return p
	}
	p = np
	for {
		c := s.classOf(p, big)
		if c != clBlank && c != clNL {
			break
		}
		np, ok := s.stepBack(p)
		if !ok {
			return p
		}
		p = np
	}
	// Walk to the start of this run.
	c := s.classOf(p, big)
	for {
		np, ok := s.stepBack(p)
		if !ok {
			return p
		}
		if s.classOf(np, big) != c {
			return p
		}
		p = np
	}
}

func (e *Engine) wordEnd(cur Pos, count int, big bool) motion {
	p := cur
	for i := 0; i < count; i++ {
		p = e.wordEndOnce(p, big)
	}
	// The word ends with any combining marks on its last character, so an
	// operator takes them too; the cursor itself rests on the character.
	if ln := e.scr.lineView(p.Line); p.Col < len(ln) {
		nb, _ := nextBase(ln, p.Col)
		p.Col = nb - 1
	}
	return motion{to: p, inclusive: true}
}

func (e *Engine) wordEndOnce(p Pos, big bool) Pos {
	s := e.scr
	np, ok := s.stepFwd(p)
	if !ok {
		return p
	}
	p = np
	for {
		c := s.classOf(p, big)
		if c != clBlank && c != clNL {
			break
		}
		np, ok := s.stepFwd(p)
		if !ok {
			return p
		}
		p = np
	}
	// Walk to the end of this run.
	c := s.classOf(p, big)
	for {
		np, ok := s.stepFwd(p)
		if !ok {
			return p
		}
		if s.classOf(np, big) != c {
			return p
		}
		p = np
	}
}

// Operator word motions (any operator with w or W) follow nvi's fword
// (vi/v_word.c), which walks a character-stream cursor (vcs, vi/getc.c) and
// differs from a plain w:
//   - cw on a blank changes only that blank (count 1);
//   - the last word of the count stops at the end of that word, so cw on a
//     one-letter word or on a word's last letter changes just to the end of
//     the word (d and y also eat the blanks after it, but never move off the
//     line);
//   - an empty or all-blank line is a word; leaving it skips the line break,
//     any further empty lines and leading blanks, so dw there removes the line
//     break and cw joins the typed text to the next line.
// opWordForward returns the motion with its exclusive end already final
// (motion.exact), so operate does not apply the column-0 adjustment.

// fspace eats forward over blanks without leaving the line; mirrors cs_fspace.
func (c *vcs) fspace() {
	for c.flags == csOK && isCsBlank(c.ch) {
		c.next()
	}
}

// opWordForward is nvi's fword for an operator (ISMOTION) motion: op is the
// operator (c, d and y have special cases; ! < > ~ do not), big selects W.
func (e *Engine) opWordForward(cur Pos, count int, big bool, op rune) motion {
	s := e.scr
	c := s.csInit(cur.Line, cur.Col)
	cnt := count
	inword := func(r rune) bool { return big || isWordRune(r) }

	// done is fword's "goto ret": c is the end of the motion.
	done := false
	if c.flags == csEMP || (c.flags == csOK && isCsBlank(c.ch)) {
		if c.flags != csEMP && cnt == 1 && op == 'c' {
			// cw on a blank changes only that blank.
			return motion{to: Pos{Line: cur.Line, Col: cur.Col + 1}, exact: true}
		} else if c.flags != csEMP && cnt == 1 && (op == 'd' || op == 'y') {
			c.fspace()
			done = true
		} else {
			c.fblank()
			cnt--
		}
	}
	for !done && cnt > 0 {
		cnt--
		state := c.flags == csOK && inword(c.ch)
		for {
			c.next()
			if c.flags == csEOF {
				done = true
				break
			}
			if c.flags != csOK || isCsBlank(c.ch) || inword(c.ch) != state {
				break
			}
		}
		if done {
			break
		}
		// The last word: c stops at the end of the word, d and y also eat
		// the blanks after it; none of them leaves the line.
		if cnt == 0 {
			if op == 'd' || op == 'y' {
				c.fspace()
			}
			break
		}
		if c.flags != csOK || isCsBlank(c.ch) {
			c.fblank()
		}
		if c.flags == csEOF {
			break
		}
	}
	// nvi's m_stop is inclusive and is backed up one column when the walk
	// ended on a character, so the exclusive end is that character. Otherwise
	// (line end, empty line, end of file) the stop column itself is included.
	// From column 0 nvi's back-up wraps the unsigned column (D003: the cut
	// then takes the whole next line, or at the last line deletes it); the
	// intended end, the line break before that character, is used instead.
	end := Pos{Line: c.lno, Col: c.cno}
	if end.Line == cur.Line && end.Col < cur.Col {
		// From a line of only blanks at the end of the file the stream
		// starts and ends in column 0 (cs_init): nvi swaps the reversed
		// range, which then runs from column 0 through the cursor,
		// inclusive, so dw and cw take every blank (D382).
		return motion{to: end, inclusive: true, back: true}
	}
	if c.flags != csOK {
		if n := s.lineLen(c.lno); end.Col < n {
			// Past the character and any combining marks on it.
			end.Col, _ = nextBase(s.lineView(c.lno), end.Col)
		} else {
			end.Col = n
		}
	}
	return motion{to: end, exact: true}
}

// useOpWord reports whether a w/W target of operator op goes through
// opWordForward: for every operator, as nvi runs fword for every motion
// component (D002, D003, D001: the last word never takes the line break,
// even when the next line is indented). An empty buffer keeps wordForward.
func (e *Engine) useOpWord(op rune) bool {
	return op != 0 && e.scr.store.Lines() != 0
}
