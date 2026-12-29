package engine

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/rivo/uniseg"
	"golang.org/x/text/unicode/norm"
)

// colonWordStart returns the rune index where the blank-delimited word before
// the cursor begins (nvi txt_fc), looking no further back than from. A blank
// after a backslash, or after a literal-next character, is part of the word,
// as it is when the command runs (expandFileArgs).
func colonWordStart(colon []rune, from int) int {
	start := from
	for i := from; i < len(colon); i++ {
		switch r := colon[i]; {
		case r == '\\' || isLiteralNext(r):
			i++
		case isExBlank(r):
			start = i + 1
		}
	}
	return start
}

// unquoteBlanks is a file name typed on the colon line as the directory has
// it: without the backslash, or literal-next character, before a blank.
func unquoteBlanks(word []rune) string {
	var b strings.Builder
	for i := 0; i < len(word); i++ {
		if (word[i] == '\\' || isLiteralNext(word[i])) && i+1 < len(word) {
			if !isExBlank(word[i+1]) {
				b.WriteRune(word[i])
			}
			i++
		}
		b.WriteRune(word[i])
	}
	return b.String()
}

// quoteBlanks puts a backslash before each blank in a file name, so that the
// name is one word on the colon line (D607).
func quoteBlanks(name string) string {
	return strings.NewReplacer(" ", `\ `, "\t", "\\\t").Replace(name)
}

// exFilePathCmds lists the ex commands every argument of which is a file or
// directory name. Of the other commands colonCompleteAt knows, ! takes a shell
// command, cscope a subcommand first, fg a screen, and visual a file only from
// vi.
var exFilePathCmds = map[string]bool{
	"edit":    true,
	"ex":      true,
	"next":    true,
	"vsplit":  true,
	"write":   true,
	"wn":      true,
	"wq":      true,
	"xit":     true,
	"read":    true,
	"file":    true,
	"source":  true,
	"recover": true,
	"mkexrc":  true,
	"cd":      true,
	"chdir":   true,
}

// completeKind is what the word before the cursor names.
type completeKind uint8

const (
	completeNone   completeKind = iota
	completeFile                // a file or directory
	completeScreen              // a background screen (:fg)
)

// colonCompleteAt tells what the filec character completes on the line being
// typed, and where on it the word to complete can start at the earliest. nvi
// completes any word (vi/v_txt.c); govi's filec is <tab> by default, so it
// completes only where a name can be and leaves a <tab> elsewhere, as in
// ":s/a/<tab>/", alone.
func (e *Engine) colonCompleteAt() (kind completeKind, from int) {
	s := e.scr
	if s.mode == ModeExColon && s.cmdPrefix == '!' {
		return completeFile, 0 // the filter prompt: a shell command
	}
	p := &exParser{e: e, s: s.colon}
	p.skipBlanks()
	// Step over the addresses by their syntax only. Evaluating them could
	// have side effects, such as a search address setting the last search
	// pattern, which a <tab> must not cause.
	skipAddrSyntax(p)
	p.skipBlanks()
	name := p.parseName()
	if name == "" {
		return completeNone, 0
	}
	def, _, err := p.lookupName(name, &exCmd{})
	if err != nil {
		return completeNone, 0
	}
	if def.full == "!" {
		return completeFile, p.pos
	}
	nameEnd := p.pos
	if p.peek() == '!' && def.full != "read" {
		p.next()
		nameEnd = p.pos
	}
	p.skipBlanks()

	switch {
	case def.full == "fg":
		// The whole argument is one name, blanks and all.
		if p.pos > nameEnd {
			return completeScreen, p.pos
		}
		return completeNone, 0
	case def.full == "cscope":
		sub := p.pos
		for !p.eof() && p.peek() != ' ' && p.peek() != '\t' {
			p.next()
		}
		cs := lookupCscopeCmd(string(p.s[sub:p.pos]))
		if p.pos == sub || cs == nil || cs.name != "add" {
			return completeNone, 0
		}
		nameEnd = p.pos
		p.skipBlanks()
	case def.full == "visual":
		if e.onExScreen() {
			return completeNone, 0 // it takes a window size there
		}
	case !exFilePathCmds[def.full]:
		return completeNone, 0
	}

	// The name can follow the ! of ":r !cmd" and ":w !cmd", and the >> of
	// ":w >>file", with no blank between.
	switch rest := string(p.s[p.pos:]); {
	case strings.HasPrefix(rest, "!") && (def.full == "read" || def.full == "write"):
		return completeFile, p.pos + 1
	case strings.HasPrefix(rest, ">>") && (def.full == "write" || def.full == "wn" || def.full == "wq"):
		return completeFile, p.pos + 2
	}
	if p.pos == nameEnd {
		return completeNone, 0 // still on the command name, or ":e!file"
	}
	return completeFile, p.pos
}

// skipAddrSyntax moves p past a leading ex address range without evaluating
// it: line numbers, . $ % + - , ; blanks, 'x marks and /re/ or ?re? searches
// (a backslash escapes the next character; an unclosed search runs to the end).
func skipAddrSyntax(p *exParser) {
	for !p.eof() {
		switch c := p.peek(); {
		case c >= '0' && c <= '9', c == '.', c == '$', c == '%', c == '+',
			c == '-', c == ',', c == ';', c == ' ', c == '\t':
			p.next()
		case c == '\'':
			p.next()
			if !p.eof() {
				p.next()
			}
		case c == '/' || c == '?':
			p.next()
			for !p.eof() {
				r := p.next()
				if r == '\\' && !p.eof() {
					p.next()
				} else if r == c {
					break
				}
			}
		default:
			return
		}
	}
}

func (e *Engine) colonFilecKey(ev KeyEvent) bool {
	fc := e.scr.opts.Str("filec")
	if fc == "" {
		return false
	}
	ch := rune(fc[0])
	if ev.Rune == ch {
		return true
	}
	return ch == '\t' && ev.Key == KeyTab
}

// colonComplete completes the word before the cursor on the colon line, which
// starts no earlier than from (nvi txt_fc / argv_lexp).
func (e *Engine) colonComplete(kind completeKind, from int) {
	e.ensureCwd()
	isDir := func(name string) bool {
		if kind == completeScreen {
			return false
		}
		info, err := os.Stat(e.resolvePath(strings.TrimSuffix(name, "/")))
		return err == nil && info.IsDir()
	}
	trydir := false
	for {
		var matches []string
		var err error
		start := from
		word := string(e.scr.colon[start:])
		quote := quoteBlanks
		if kind == completeScreen {
			quote = func(name string) string { return name } // :fg takes the blanks as they are
			matches = e.bgNames(word)
		} else {
			start = colonWordStart(e.scr.colon, from)
			word = unquoteBlanks(e.scr.colon[start:])
			matches, err = globFileNames(word, e.cwd)
		}
		if err != nil {
			e.fe.Bell()
			return
		}
		switch len(matches) {
		case 0:
			if !trydir {
				e.fe.Bell()
			}
			return
		case 1:
			repl := matches[0]
			if repl == word {
				if isDir(repl) {
					if !trydir {
						e.replaceColonWord(start, quote(strings.TrimSuffix(repl, "/")+"/"))
						trydir = true
						continue
					}
					e.fe.Bell()
					return
				}
				if !trydir {
					e.fe.Bell()
				}
				return
			}
			e.replaceColonWord(start, quote(repl))
			if isDir(repl) {
				e.scr.colon = append(e.scr.colon, '/')
				trydir = true
				continue
			}
			e.fe.Render(e.curView(), ChangeSet{MessageChanged: true})
			return
		default:
			// Several matches: list them above the colon line and extend
			// the word to the longest prefix they share (nvi txt_fc,
			// txt_fc_col). The list goes at the next key.
			e.filecList(matches)
			prefix := commonNamePrefix(matches)
			// Extend when the directory names share more than the typed
			// word, comparing in one normalization form so an NFC word
			// still grows to the NFD names (and the reverse). The text
			// put on the line is the names as stored, not a normalized
			// rewrite of what was typed.
			if completionExtends(prefix, word) {
				e.replaceColonWord(start, quote(prefix))
			}
			return
		}
	}
}

// bgNames returns the names :fg takes that start with word: a background
// screen's file name, or its last component where only that matches and one
// screen alone has it (see takeBg).
func (e *Engine) bgNames(word string) []string {
	bases := map[string]int{}
	for _, s := range e.bg {
		bases[filepath.Base(s.name)]++
	}
	var names []string
	for _, s := range e.bg {
		base := filepath.Base(s.name)
		switch {
		case s.name == "":
		case fileNameHasPrefix(s.name, word) || word == "":
			names = append(names, s.name)
		case !fileNameHasPrefix(base, word):
		case bases[base] > 1:
			names = append(names, s.name)
		default:
			names = append(names, base)
		}
	}
	sort.Strings(names)
	return slices.Compact(names)
}

// filecList shows the file names that match on the screen above the colon
// line, in columns on 6-column boundaries, sorted down the columns, less any
// directory prefix they all share (nvi txt_fc_col). They go through the
// message area, so more than a screenful scrolls.
func (e *Engine) filecList(names []string) {
	prefix := 0
	if i := strings.LastIndex(names[0], "/"); i >= 0 {
		prefix = i + 1
		for _, n := range names[1:] {
			if len(n) < prefix || n[:prefix] != names[0][:prefix] {
				prefix = 0
				break
			}
		}
	}
	shown := make([]string, len(names))
	colwidth := 0
	for i, n := range names {
		shown[i] = msgDisplayText(n[prefix:])
		if w := msgWidth(shown[i]); w > colwidth {
			colwidth = w
		}
	}
	colwidth += 6 - colwidth%6 // COL_OFF(colwidth, 6)

	s := e.scr
	a := e.msgAreaFor(s)
	a.filec = true
	if colwidth > a.cols {
		for _, n := range shown {
			a.output(MsgNone, n+"\n")
		}
		return
	}
	// nvi divides by numcols, which is 0 when colwidth == cols (names of
	// cols-6 to cols-1 columns): a SIGFPE on x86, and on arm64, where the
	// quotient is 0, an empty list.  Lay them out one name per row.
	numcols := max((a.cols-1)/colwidth, 1)
	numrows := 1
	if len(shown) > numcols {
		numrows = (len(shown) + numcols - 1) / numcols
	}
	for row := 0; row < numrows; row++ {
		var b strings.Builder
		for base, col := row, 0; col < numcols; col++ {
			b.WriteString(shown[base])
			cnt := msgWidth(shown[base])
			if base += numrows; base >= len(shown) {
				break
			}
			b.WriteString(strings.Repeat(" ", colwidth-cnt))
		}
		a.output(MsgNone, b.String()+"\n")
	}
	a.output(MsgNone, "\n")
}

// commonNamePrefix returns the longest prefix all of names share that ends
// between two characters in each of them. nvi's txt_fc compares whole
// characters, so a multibyte character the names do not all have is left
// out entirely, never cut to its leading bytes; govi also stops before a
// combining mark or any other part of a character (grapheme cluster) the
// names do not share, so "cafe" is not taken from the decomposed names
// "cafe\u0301x" and "cafe\u0300x".
func commonNamePrefix(names []string) string {
	prefix := names[0]
	for _, m := range names[1:] {
		n := 0
		for n < len(prefix) && n < len(m) {
			_, size := utf8.DecodeRuneInString(prefix[n:])
			if n+size > len(m) || prefix[n:n+size] != m[n:n+size] {
				break
			}
			n += size
		}
		prefix = prefix[:n]
	}
	// Back up to a boundary between grapheme clusters in every name; a cut
	// in one name may fall inside a cluster of another, so go round until
	// none moves it.
	for changed := true; changed; {
		changed = false
		for _, m := range names {
			if n := graphemeFloor(m, len(prefix)); n < len(prefix) {
				prefix, changed = prefix[:n], true
			}
		}
	}
	return prefix
}

// graphemeFloor returns the largest offset at most n in s that falls between
// two grapheme clusters.
func graphemeFloor(s string, n int) int {
	if n >= len(s) {
		return len(s)
	}
	end, state, rest := 0, -1, s
	for rest != "" {
		var cluster string
		cluster, rest, _, state = uniseg.FirstGraphemeClusterInString(rest, state)
		if end+len(cluster) > n {
			break
		}
		end += len(cluster)
	}
	return end
}

func (e *Engine) replaceColonWord(start int, repl string) {
	// The replacement is the directory entry as stored. Normalizing it
	// (the colon line used to be rewritten to NFC) makes the next
	// completion compare an NFC word with NFD names and match nothing.
	e.scr.colon = append(append([]rune(nil), e.scr.colon[:start]...), []rune(repl)...)
}

// completionExtends reports whether prefix, a shared prefix of directory
// entries, adds characters beyond word. The two are compared as bytes and,
// when the user typed the other normalization form, as NFC.
func completionExtends(prefix, word string) bool {
	if prefix == "" || prefix == word {
		return false
	}
	if strings.HasPrefix(prefix, word) && len(prefix) > len(word) {
		return true
	}
	pp, pw := norm.NFC.String(prefix), norm.NFC.String(word)
	return pp != pw && strings.HasPrefix(pp, pw) && len(pp) > len(pw)
}

// fileNameHasPrefix reports whether name has prefix, either as bytes or in
// NFC, so a name stored decomposed matches a composed word and the reverse.
func fileNameHasPrefix(name, prefix string) bool {
	if strings.HasPrefix(name, prefix) {
		return true
	}
	if prefix == "" {
		return false
	}
	return strings.HasPrefix(norm.NFC.String(name), norm.NFC.String(prefix))
}

// globFileNames returns file names relative to cwd matching word as a prefix
// glob (word plus implicit *).
func globFileNames(word, cwd string) ([]string, error) {
	word = expandPathTilde(word, cwd)
	dirPart, prefix := splitFilePattern(word)
	searchDir, displayDir := fileCompletionSearchDir(dirPart, cwd)
	entries, err := os.ReadDir(searchDir)
	if err != nil {
		return nil, err
	}
	var matches []string
	for _, ent := range entries {
		name := ent.Name()
		if prefix == "" && strings.HasPrefix(name, ".") {
			continue
		}
		if prefix != "" && !fileNameHasPrefix(name, prefix) {
			continue
		}
		match := name
		if displayDir != "" {
			match = joinDisplayPath(displayDir, name)
		}
		matches = append(matches, match)
	}
	sort.Strings(matches)
	return matches, nil
}

func splitFilePattern(word string) (dir, prefix string) {
	if word == "" {
		return "", ""
	}
	if i := strings.LastIndex(word, "/"); i >= 0 {
		return word[:i+1], word[i+1:]
	}
	return "", word
}

// fileCompletionSearchDir maps the directory portion of a colon-line path to the
// directory to read and the prefix to show when building match strings.
func fileCompletionSearchDir(dirPart, cwd string) (searchDir, displayDir string) {
	if dirPart == "" {
		return cwd, ""
	}
	if strings.HasPrefix(dirPart, "/") {
		searchDir = filepath.Clean(dirPart)
		if searchDir == "." {
			searchDir = "/"
		}
		return searchDir, searchDir
	}
	searchDir = filepath.Join(cwd, dirPart)
	return searchDir, dirPart
}

func joinDisplayPath(dir, name string) string {
	if dir == "/" {
		return "/" + name
	}
	dir = strings.TrimSuffix(dir, "/")
	if dir == "" {
		return name
	}
	return dir + "/" + name
}

func expandPathTilde(word, cwd string) string {
	if word == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
		return word
	}
	if strings.HasPrefix(word, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, word[2:])
		}
	}
	return word
}
