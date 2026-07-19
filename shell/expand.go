package shell

import (
	"fmt"
	"os"
	"os/user"
	"strconv"
	"strings"
)

type expMode int

const (
	modeFields expMode = iota // full expansion: field splitting + globbing
	modeSingle                // single string: quotes processed, no split/glob
	modeHere                  // heredoc body: only $, `, and \ before $ ` \ are special
)

type fieldT struct {
	lit string // literal text
	pat string // pattern form: quoted characters are backslash-escaped
}

type expander struct {
	s    *Shell
	io   *IO
	mode expMode

	fields []fieldT
	lit    []byte
	pat    []byte
	set    bool // current field is real even if empty

	segAdded bool // inside "...": anything was added
	segHadAt bool // inside "...": contained $@ expansion
}

func (s *Shell) expandFields(w *Word, sio *IO) ([]string, error) {
	e := &expander{s: s, io: sio, mode: modeFields}
	if err := e.scan(w.Raw); err != nil {
		return nil, err
	}
	return e.finish(), nil
}

func (s *Shell) expandOne(w *Word, sio *IO) (string, error) {
	lit, _, err := s.expandBoth(w.Raw, sio)
	return lit, err
}

// expandBoth returns both the literal and pattern forms of a word.
func (s *Shell) expandBoth(raw string, sio *IO) (string, string, error) {
	e := &expander{s: s, io: sio, mode: modeSingle}
	if err := e.scan(raw); err != nil {
		return "", "", err
	}
	e.delim()
	if len(e.fields) == 0 {
		return "", "", nil
	}
	lit, pat := "", ""
	for i, f := range e.fields {
		if i > 0 {
			lit += " "
			pat += " "
		}
		lit += f.lit
		pat += f.pat
	}
	return lit, pat, nil
}

func (s *Shell) expandHere(body string, sio *IO) (string, error) {
	e := &expander{s: s, io: sio, mode: modeHere}
	if err := e.scan(body); err != nil {
		return "", err
	}
	e.delim()
	if len(e.fields) == 0 {
		return "", nil
	}
	return e.fields[0].lit, nil
}

func (e *expander) addLit(text string, quoted bool) {
	e.lit = append(e.lit, text...)
	if quoted {
		e.pat = append(e.pat, escapeGlob(text)...)
	} else {
		e.pat = append(e.pat, text...)
	}
	if len(text) > 0 {
		e.segAdded = true
	}
}

func (e *expander) delim() {
	if e.set || len(e.lit) > 0 {
		e.fields = append(e.fields, fieldT{string(e.lit), string(e.pat)})
	}
	e.lit, e.pat = nil, nil
	e.set = false
}

// addUnquoted adds an unquoted expansion result, applying field splitting
// in modeFields.
func (e *expander) addUnquoted(val string) {
	if e.mode != modeFields {
		e.addLit(val, false)
		return
	}
	pieces, lead, trail := splitIFS(val, e.s.ifs())
	if lead {
		e.delim()
	}
	for i, pc := range pieces {
		if i > 0 {
			e.delim()
		}
		e.addLit(pc, false)
		e.set = true
	}
	if trail {
		e.delim()
	}
}

func (e *expander) addValue(val string, inDQ bool) {
	if inDQ {
		e.addLit(val, true)
		return
	}
	e.addUnquoted(val)
}

func (e *expander) starSep() string {
	ifs := e.s.ifs()
	if ifs == "" {
		return ""
	}
	return string([]rune(ifs)[0])
}

// addParams handles $@ / $* and their ${...} forms.
func (e *expander) addParams(vals []string, star, inDQ bool) {
	if e.mode != modeFields {
		sep := " "
		if star && inDQ {
			sep = e.starSep()
		}
		e.addLit(strings.Join(vals, sep), true)
		return
	}
	if inDQ {
		if star {
			e.addLit(strings.Join(vals, e.starSep()), true)
			e.segAdded = true
			return
		}
		e.segHadAt = true
		for i, p := range vals {
			if i > 0 {
				e.delim()
			}
			e.addLit(p, true)
			e.set = true
		}
		if len(vals) > 0 {
			e.segAdded = true
		}
		return
	}
	for i, p := range vals {
		if i > 0 {
			e.delim()
		}
		e.addUnquoted(p)
	}
}

func (e *expander) finish() []string {
	e.delim()
	var out []string
	for _, f := range e.fields {
		if e.mode == modeFields && !e.s.opts.noglob && hasGlobChar(f.pat) {
			if ms := globPattern(f.pat); len(ms) > 0 {
				out = append(out, ms...)
				continue
			}
		}
		out = append(out, f.lit)
	}
	return out
}

func (e *expander) scan(raw string) error {
	i := 0
	if e.mode != modeHere && strings.HasPrefix(raw, "~") {
		i = e.tilde(raw)
	}
	for i < len(raw) {
		c := raw[i]
		if e.mode == modeHere {
			switch c {
			case '\\':
				if i+1 < len(raw) && strings.IndexByte("$`\\", raw[i+1]) >= 0 {
					e.addLit(string(raw[i+1]), true)
					i += 2
				} else {
					e.addLit("\\", true)
					i++
				}
			case '$':
				ni, err := e.dollar(raw, i, true)
				if err != nil {
					return err
				}
				i = ni
			case '`':
				ni, err := e.backquote(raw, i, true)
				if err != nil {
					return err
				}
				i = ni
			default:
				e.addLit(string(c), true)
				i++
			}
			continue
		}
		switch c {
		case '\'':
			end := strings.IndexByte(raw[i+1:], '\'')
			if end < 0 {
				e.addLit(raw[i+1:], true)
				i = len(raw)
			} else {
				e.addLit(raw[i+1:i+1+end], true)
				i += end + 2
			}
			e.set = true
		case '"':
			ni, err := e.doubleQuote(raw, i)
			if err != nil {
				return err
			}
			i = ni
		case '\\':
			if i+1 < len(raw) {
				if raw[i+1] == '\n' {
					i += 2
					continue
				}
				e.addLit(string(raw[i+1]), true)
				i += 2
			} else {
				e.addLit("\\", true)
				i++
			}
		case '$':
			ni, err := e.dollar(raw, i, false)
			if err != nil {
				return err
			}
			i = ni
		case '`':
			ni, err := e.backquote(raw, i, false)
			if err != nil {
				return err
			}
			i = ni
		default:
			e.addLit(string(c), false)
			i++
		}
	}
	return nil
}

func (e *expander) tilde(raw string) int {
	j := 1
	for j < len(raw) && isNameChar(raw[j], 1) {
		j++
	}
	if j < len(raw) && raw[j] != '/' {
		return 0
	}
	name := raw[1:j]
	var home string
	if name == "" {
		home, _ = e.s.getVar("HOME")
		if home == "" {
			home, _ = os.UserHomeDir()
		}
	} else if u, err := user.Lookup(name); err == nil {
		home = u.HomeDir
	}
	if home == "" {
		return 0
	}
	e.addLit(home, true)
	return j
}

func (e *expander) doubleQuote(raw string, i int) (int, error) {
	i++ // opening "
	savedAdded, savedAt := e.segAdded, e.segHadAt
	e.segAdded, e.segHadAt = false, false
	for i < len(raw) && raw[i] != '"' {
		c := raw[i]
		switch c {
		case '\\':
			if i+1 < len(raw) {
				n := raw[i+1]
				if n == '\n' {
					i += 2
					continue
				}
				if strings.IndexByte("$`\"\\", n) >= 0 {
					e.addLit(string(n), true)
					i += 2
					continue
				}
			}
			e.addLit("\\", true)
			i++
		case '$':
			ni, err := e.dollar(raw, i, true)
			if err != nil {
				return 0, err
			}
			i = ni
		case '`':
			ni, err := e.backquote(raw, i, true)
			if err != nil {
				return 0, err
			}
			i = ni
		default:
			e.addLit(string(c), true)
			i++
		}
	}
	if i < len(raw) {
		i++ // closing "
	}
	// An empty "" yields an empty field, but "$@" with no positional
	// parameters yields no field at all.
	if e.segAdded || !e.segHadAt {
		e.set = true
	}
	e.segAdded = e.segAdded || savedAdded
	e.segHadAt = savedAt
	return i, nil
}

// dollar handles an expansion starting at raw[i] == '$'.
// Returns the index after the construct.
func (e *expander) dollar(raw string, i int, inDQ bool) (int, error) {
	i++ // $
	if i >= len(raw) {
		e.addLit("$", inDQ)
		return i, nil
	}
	c := raw[i]
	switch {
	case c == '(' && i+1 < len(raw) && raw[i+1] == '(':
		l := &lexer{src: raw, pos: i + 2}
		l.scanParens(2, true)
		end := l.pos
		content := raw[i+2 : max(i+2, end-2)]
		pre, err := e.s.expandHere(content, e.io)
		if err != nil {
			return 0, err
		}
		n, err := e.s.arith(pre)
		if err != nil {
			return 0, fmt.Errorf("arithmetic: %v", err)
		}
		e.addValue(strconv.FormatInt(n, 10), inDQ)
		return end, nil
	case c == '(':
		l := &lexer{src: raw, pos: i + 1}
		l.scanParens(1, false)
		end := l.pos
		content := raw[i+1 : max(i+1, end-1)]
		out, err := e.s.commandSubst(content, e.io)
		if err != nil {
			return 0, err
		}
		e.addValue(out, inDQ)
		return end, nil
	case c == '{':
		l := &lexer{src: raw, pos: i + 1}
		l.scanBraces()
		end := l.pos
		content := raw[i+1 : max(i+1, end-1)]
		vals, star, multi, err := e.expandParam(content, inDQ)
		if err != nil {
			return 0, err
		}
		if multi {
			e.addParams(vals, star, inDQ)
		} else if len(vals) > 0 {
			e.addValue(vals[0], inDQ)
		}
		return end, nil
	case c == '@' || c == '*':
		e.addParams(append([]string(nil), e.s.params...), c == '*', inDQ)
		return i + 1, nil
	case c >= '0' && c <= '9':
		e.addValue(e.s.positional(int(c-'0')), inDQ)
		return i + 1, nil
	case c == '?' || c == '$' || c == '#' || c == '!' || c == '-':
		v, _ := e.s.specialVar(string(c))
		e.addValue(v, inDQ)
		return i + 1, nil
	case isNameChar(c, 0):
		j := i
		for j < len(raw) && isNameChar(raw[j], 1) {
			j++
		}
		name := raw[i:j]
		v, ok := e.s.getVar(name)
		if !ok && e.s.opts.nounset {
			return 0, fmt.Errorf("%s: parameter not set", name)
		}
		e.addValue(v, inDQ)
		return j, nil
	default:
		e.addLit("$", inDQ)
		return i, nil
	}
}

func (e *expander) backquote(raw string, i int, inDQ bool) (int, error) {
	i++ // opening `
	var b strings.Builder
	for i < len(raw) {
		c := raw[i]
		if c == '\\' && i+1 < len(raw) {
			n := raw[i+1]
			if n == '$' || n == '`' || n == '\\' {
				b.WriteByte(n)
				i += 2
				continue
			}
			b.WriteByte(c)
			i++
			continue
		}
		if c == '`' {
			i++
			out, err := e.s.commandSubst(b.String(), e.io)
			if err != nil {
				return 0, err
			}
			e.addValue(out, inDQ)
			return i, nil
		}
		b.WriteByte(c)
		i++
	}
	return 0, fmt.Errorf("unterminated backquote")
}

// subExpand expands a word in modeSingle context, returning (lit, pat).
func (e *expander) subExpand(word string) (string, string, error) {
	return e.s.expandBoth(word, e.io)
}

// expandParam handles the contents of ${...}.
func (e *expander) expandParam(content string, inDQ bool) (vals []string, star, multi bool, err error) {
	if content == "" {
		return nil, false, false, fmt.Errorf("bad substitution: ${}")
	}
	// ${#name}: length
	if content[0] == '#' && len(content) > 1 {
		rest := content[1:]
		if rest == "@" || rest == "*" {
			return []string{strconv.Itoa(len(e.s.params))}, false, false, nil
		}
		if validName(rest) {
			v, _ := e.s.getVar(rest)
			return []string{strconv.Itoa(len([]rune(v)))}, false, false, nil
		}
		if n, aerr := strconv.Atoi(rest); aerr == nil {
			return []string{strconv.Itoa(len([]rune(e.s.positional(n))))}, false, false, nil
		}
	}
	// parse the parameter name
	var name string
	i := 0
	c := content[0]
	switch {
	case strings.IndexByte("@*#?-$!", c) >= 0:
		name = string(c)
		i = 1
	case c >= '0' && c <= '9':
		for i < len(content) && content[i] >= '0' && content[i] <= '9' {
			i++
		}
		name = content[:i]
	case isNameChar(c, 0):
		for i < len(content) && isNameChar(content[i], 1) {
			i++
		}
		name = content[:i]
	default:
		return nil, false, false, fmt.Errorf("bad substitution: ${%s}", content)
	}
	rest := content[i:]

	// fetch the value(s)
	var isSet bool
	isParams := name == "@" || name == "*"
	if isParams {
		vals = append([]string(nil), e.s.params...)
		star = name == "*"
		multi = true
		isSet = len(vals) > 0
	} else if v, ok := e.s.specialVar(name); name == "?" || name == "$" || name == "#" || name == "!" || name == "-" {
		vals = []string{v}
		isSet = true
		_ = ok
	} else if n, aerr := strconv.Atoi(name); aerr == nil {
		vals = []string{e.s.positional(n)}
		isSet = n == 0 || n <= len(e.s.params)
	} else {
		v, ok := e.s.getVar(name)
		vals = []string{v}
		isSet = ok
	}

	if rest == "" {
		if !isSet && !isParams && e.s.opts.nounset {
			return nil, false, false, fmt.Errorf("%s: parameter not set", name)
		}
		return vals, star, multi, nil
	}

	// parse the operator
	var op string
	for _, cand := range []string{":-", ":=", ":+", ":?", "##", "%%", "-", "=", "+", "?", "#", "%"} {
		if strings.HasPrefix(rest, cand) {
			op = cand
			break
		}
	}
	if op == "" {
		return nil, false, false, fmt.Errorf("bad substitution: ${%s}", content)
	}
	word := rest[len(op):]

	null := !isSet || (len(vals) == 1 && vals[0] == "") || (isParams && len(vals) == 0)
	trigger := !isSet
	if op[0] == ':' {
		trigger = null
	}

	switch op {
	case ":-", "-":
		if trigger {
			w, _, werr := e.subExpand(word)
			if werr != nil {
				return nil, false, false, werr
			}
			return []string{w}, false, false, nil
		}
		return vals, star, multi, nil
	case ":=", "=":
		if trigger {
			if !validName(name) {
				return nil, false, false, fmt.Errorf("%s: cannot assign", name)
			}
			w, _, werr := e.subExpand(word)
			if werr != nil {
				return nil, false, false, werr
			}
			e.s.setVar(name, w)
			return []string{w}, false, false, nil
		}
		return vals, star, multi, nil
	case ":?", "?":
		if trigger {
			msg := "parameter null or not set"
			if word != "" {
				if w, _, werr := e.subExpand(word); werr == nil {
					msg = w
				}
			}
			return nil, false, false, fmt.Errorf("%s: %s", name, msg)
		}
		return vals, star, multi, nil
	case ":+", "+":
		if !trigger {
			w, _, werr := e.subExpand(word)
			if werr != nil {
				return nil, false, false, werr
			}
			return []string{w}, false, false, nil
		}
		return []string{""}, false, false, nil
	case "#", "##", "%", "%%":
		_, pat, werr := e.subExpand(word)
		if werr != nil {
			return nil, false, false, werr
		}
		out := make([]string, len(vals))
		for k, v := range vals {
			if op[0] == '#' {
				out[k] = stripPrefix(v, pat, len(op) == 2)
			} else {
				out[k] = stripSuffix(v, pat, len(op) == 2)
			}
		}
		return out, star, multi, nil
	}
	return nil, false, false, fmt.Errorf("bad substitution: ${%s}", content)
}

func stripPrefix(val, pat string, longest bool) string {
	rs := []rune(val)
	if longest {
		for i := len(rs); i >= 0; i-- {
			if matchPat(pat, string(rs[:i])) {
				return string(rs[i:])
			}
		}
	} else {
		for i := 0; i <= len(rs); i++ {
			if matchPat(pat, string(rs[:i])) {
				return string(rs[i:])
			}
		}
	}
	return val
}

func stripSuffix(val, pat string, longest bool) string {
	rs := []rune(val)
	if longest {
		for i := 0; i <= len(rs); i++ {
			if matchPat(pat, string(rs[i:])) {
				return string(rs[:i])
			}
		}
	} else {
		for i := len(rs); i >= 0; i-- {
			if matchPat(pat, string(rs[i:])) {
				return string(rs[:i])
			}
		}
	}
	return val
}

// splitIFS splits val on IFS. lead/trail report whether val begins/ends
// with a delimiter (so adjacent text becomes a separate field).
func splitIFS(val, ifs string) (out []string, lead, trail bool) {
	if val == "" {
		return nil, false, false
	}
	if ifs == "" {
		return []string{val}, false, false
	}
	var ws, hard string
	for _, r := range ifs {
		if r == ' ' || r == '\t' || r == '\n' {
			ws += string(r)
		} else {
			hard += string(r)
		}
	}
	isWS := func(c byte) bool { return ws != "" && strings.IndexByte(ws, c) >= 0 }
	isHard := func(c byte) bool { return hard != "" && strings.IndexByte(hard, c) >= 0 }
	n := len(val)
	lead = isWS(val[0]) || isHard(val[0])
	trail = isWS(val[n-1]) || isHard(val[n-1])
	i := 0
	for i < n && isWS(val[i]) {
		i++
	}
	var cur []byte
	started := false
	for i < n {
		c := val[i]
		if isWS(c) || isHard(c) {
			hadHard := false
			for i < n && isWS(val[i]) {
				i++
			}
			if i < n && isHard(val[i]) {
				hadHard = true
				i++
				for i < n && isWS(val[i]) {
					i++
				}
			}
			if hadHard || started {
				out = append(out, string(cur))
				cur = cur[:0]
				started = false
			}
			continue
		}
		cur = append(cur, c)
		started = true
		i++
	}
	if started {
		out = append(out, string(cur))
	}
	return out, lead, trail
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
