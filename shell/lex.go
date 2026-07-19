package shell

import "strings"

type tokKind int

const (
	tEOF tokKind = iota
	tWord
	tOp
	tNewline
	tIONum // digits immediately preceding < or >
)

type token struct {
	kind tokKind
	val  string
}

type heredoc struct {
	delim  string
	strip  bool // <<- : strip leading tabs
	quoted bool // delimiter was quoted: no expansion of body
	body   string
}

type lexer struct {
	src        string
	pos        int
	pending    []*heredoc // heredocs awaiting bodies at next newline
	lastHd     *heredoc   // heredoc created for the most recent word token
	wantHd     bool       // next word token is a heredoc delimiter
	hdStrip    bool
	incomplete bool // hit EOF inside a construct (unclosed quote, heredoc, ...)
}

func newLexer(src string) *lexer { return &lexer{src: src} }

func isMeta(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '|', '&', ';', '<', '>', '(', ')':
		return true
	}
	return false
}

func isOpStart(c byte) bool {
	switch c {
	case '|', '&', ';', '<', '>', '(', ')':
		return true
	}
	return false
}

// line returns the 1-based line number of the current position.
func (l *lexer) line() int {
	return 1 + strings.Count(l.src[:l.pos], "\n")
}

func (l *lexer) next() token {
	l.skipBlanks()
	if l.pos >= len(l.src) {
		if len(l.pending) > 0 {
			l.collectHeredocs()
		}
		return token{tEOF, ""}
	}
	c := l.src[l.pos]
	if c == '\n' {
		l.pos++
		l.collectHeredocs()
		return token{tNewline, "\n"}
	}
	if isOpStart(c) {
		return l.lexOp()
	}
	// IO number: digits directly followed by < or >
	if c >= '0' && c <= '9' {
		j := l.pos
		for j < len(l.src) && l.src[j] >= '0' && l.src[j] <= '9' {
			j++
		}
		if j < len(l.src) && (l.src[j] == '<' || l.src[j] == '>') {
			v := l.src[l.pos:j]
			l.pos = j
			return token{tIONum, v}
		}
	}
	w := l.lexWord()
	if l.wantHd {
		l.wantHd = false
		hd := &heredoc{
			delim:  unquoteDelim(w),
			strip:  l.hdStrip,
			quoted: strings.ContainsAny(w, `'"\`),
		}
		l.pending = append(l.pending, hd)
		l.lastHd = hd
	}
	return token{tWord, w}
}

func (l *lexer) skipBlanks() {
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		if c == ' ' || c == '\t' || c == '\r' {
			l.pos++
			continue
		}
		if c == '\\' && l.pos+1 < len(l.src) && l.src[l.pos+1] == '\n' {
			l.pos += 2 // line continuation
			continue
		}
		if c == '#' {
			for l.pos < len(l.src) && l.src[l.pos] != '\n' {
				l.pos++
			}
			continue
		}
		break
	}
}

func (l *lexer) lexOp() token {
	rest := l.src[l.pos:]
	for _, op := range []string{"<<-", "<<", "&&", "||", ";;", ">>", "<&", ">&", "<>", ">|"} {
		if strings.HasPrefix(rest, op) {
			l.pos += len(op)
			if op == "<<" || op == "<<-" {
				l.wantHd = true
				l.hdStrip = op == "<<-"
			}
			return token{tOp, op}
		}
	}
	c := l.src[l.pos]
	l.pos++
	return token{tOp, string(c)}
}

// lexWord scans a word, preserving all quoting in the raw text.
func (l *lexer) lexWord() string {
	start := l.pos
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		switch {
		case c == '\\':
			if l.pos+1 < len(l.src) {
				l.pos += 2
			} else {
				l.pos++
			}
		case c == '\'':
			l.scanSQ()
		case c == '"':
			l.scanDQ()
		case c == '$':
			l.scanDollar()
		case c == '`':
			l.scanBackquote()
		case isMeta(c):
			return l.src[start:l.pos]
		default:
			l.pos++
		}
	}
	return l.src[start:l.pos]
}

func (l *lexer) scanSQ() {
	l.pos++ // opening '
	for l.pos < len(l.src) && l.src[l.pos] != '\'' {
		l.pos++
	}
	if l.pos >= len(l.src) {
		l.incomplete = true
		return
	}
	l.pos++ // closing '
}

func (l *lexer) scanDQ() {
	l.pos++ // opening "
	for l.pos < len(l.src) {
		switch l.src[l.pos] {
		case '\\':
			l.pos += 2
			if l.pos > len(l.src) {
				l.pos = len(l.src)
			}
		case '"':
			l.pos++
			return
		case '$':
			l.scanDollar()
		case '`':
			l.scanBackquote()
		default:
			l.pos++
		}
	}
	l.incomplete = true
}

func (l *lexer) scanBackquote() {
	l.pos++ // opening `
	for l.pos < len(l.src) {
		switch l.src[l.pos] {
		case '\\':
			l.pos += 2
			if l.pos > len(l.src) {
				l.pos = len(l.src)
			}
		case '`':
			l.pos++
			return
		default:
			l.pos++
		}
	}
	l.incomplete = true
}

// scanDollar is called with pos at '$'; it advances past $(...), $((...)),
// or ${...}. Plain $name is left to the normal word scan.
func (l *lexer) scanDollar() {
	l.pos++ // $
	if l.pos >= len(l.src) {
		return
	}
	switch l.src[l.pos] {
	case '(':
		if l.pos+1 < len(l.src) && l.src[l.pos+1] == '(' {
			l.pos += 2
			l.scanParens(2, true)
			return
		}
		l.pos++
		l.scanParens(1, false)
	case '{':
		l.pos++
		l.scanBraces()
	}
}

func (l *lexer) scanParens(depth int, arith bool) {
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		switch c {
		case '\\':
			l.pos += 2
			if l.pos > len(l.src) {
				l.pos = len(l.src)
			}
			continue
		case '\'':
			l.scanSQ()
			continue
		case '"':
			l.scanDQ()
			continue
		case '`':
			l.scanBackquote()
			continue
		case '#':
			if !arith && l.pos > 0 && strings.IndexByte(" \t\n;(|&", l.src[l.pos-1]) >= 0 {
				for l.pos < len(l.src) && l.src[l.pos] != '\n' {
					l.pos++
				}
				continue
			}
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				l.pos++
				return
			}
		}
		l.pos++
	}
	l.incomplete = true
}

func (l *lexer) scanBraces() {
	depth := 1
	for l.pos < len(l.src) {
		switch l.src[l.pos] {
		case '\\':
			l.pos += 2
			if l.pos > len(l.src) {
				l.pos = len(l.src)
			}
			continue
		case '\'':
			l.scanSQ()
			continue
		case '"':
			l.scanDQ()
			continue
		case '`':
			l.scanBackquote()
			continue
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				l.pos++
				return
			}
		}
		l.pos++
	}
	l.incomplete = true
}

// collectHeredocs reads heredoc bodies following a newline.
func (l *lexer) collectHeredocs() {
	for _, h := range l.pending {
		var b strings.Builder
		found := false
		for l.pos < len(l.src) {
			var line string
			if nl := strings.IndexByte(l.src[l.pos:], '\n'); nl >= 0 {
				line = l.src[l.pos : l.pos+nl]
				l.pos += nl + 1
			} else {
				line = l.src[l.pos:]
				l.pos = len(l.src)
			}
			cmp := line
			if h.strip {
				cmp = strings.TrimLeft(line, "\t")
			}
			if cmp == h.delim {
				found = true
				break
			}
			if h.strip {
				line = strings.TrimLeft(line, "\t")
			}
			b.WriteString(line)
			b.WriteByte('\n')
		}
		if !found {
			l.incomplete = true
		}
		h.body = b.String()
	}
	l.pending = nil
}

// unquoteDelim removes quoting from a heredoc delimiter word.
func unquoteDelim(w string) string {
	var b strings.Builder
	i := 0
	for i < len(w) {
		switch w[i] {
		case '\\':
			if i+1 < len(w) {
				b.WriteByte(w[i+1])
				i += 2
			} else {
				i++
			}
		case '\'':
			i++
			for i < len(w) && w[i] != '\'' {
				b.WriteByte(w[i])
				i++
			}
			i++
		case '"':
			i++
			for i < len(w) && w[i] != '"' {
				if w[i] == '\\' && i+1 < len(w) {
					b.WriteByte(w[i+1])
					i += 2
					continue
				}
				b.WriteByte(w[i])
				i++
			}
			i++
		default:
			b.WriteByte(w[i])
			i++
		}
	}
	return b.String()
}
