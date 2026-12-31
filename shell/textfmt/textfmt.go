// Package textfmt is the fmt(1) text formatter as a library. It fills
// paragraphs so that each line is as close to a goal length as it can be
// without exceeding a maximum. It runs no other program and keeps no state
// between calls, so it can serve as a command inside an editor.
//
// Run is the whole command, with fmt's command line. Format is the
// formatter alone.
//
// It was written from the fmt(1) manual page and then adjusted to give the
// output of the macOS fmt, found by running that program, so that a user of
// one can use the other. It differs on purpose in these ways:
//
//   - Text that is not UTF-8 is copied, where fmt stops with an error.
//   - Zero-width characters such as the joiners in emoji and in Persian text
//     are kept, where fmt deletes them, and a character made of several code
//     points has the width it is shown with.
//   - Every line is trimmed. fmt pads an empty line with spaces under -c, and
//     leaves a tab at the end of a dot line.
//   - With -m, a short first line of the body such as "Hi" is an ordinary
//     line. fmt can take it for a header, or lose its indentation, by reading
//     on into what is left of an earlier line.
package textfmt

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

const (
	defaultGoal = 65
	maxOverGoal = 10 // how far the default maximum is above the goal

	// maxSpaces bounds the numbers that turn into runs of spaces, so that a
	// mistyped one cannot exhaust memory.
	maxSpaces = 1000000

	// headerIndent is the indentation of the lines a long mail header is
	// folded onto.
	headerIndent = 2
)

// Options controls Format. Zero is a meaningful value for some fields, so
// start from DefaultOptions rather than an empty Options.
type Options struct {
	Goal int // length to aim for
	Max  int // length not to exceed, at least Goal

	Center       bool   // -c: center each line, and do nothing else
	Mail         bool   // -m: keep mail headers apart, and fold long ones
	Dots         bool   // -n: fill lines that begin with a dot too
	Indented     bool   // -p: a paragraph's first line may be indented differently
	Squeeze      bool   // -s: collapse the blanks inside lines
	SentenceEnds string // -d: the characters that end a sentence
	OutputTab    int    // -l: leading spaces that make one tab; 0 keeps spaces
	InputTab     int    // -t: columns between tab stops in the input
}

// DefaultOptions returns the options of fmt run without arguments.
func DefaultOptions() Options {
	return Options{
		Goal:         defaultGoal,
		Max:          defaultGoal + maxOverGoal,
		SentenceEnds: ".?!",
		OutputTab:    8,
		InputTab:     8,
	}
}

func (o Options) check() error {
	switch {
	case o.Goal < 1:
		return errors.New("goal length must be positive")
	case o.Max < 1:
		return errors.New("max length must be positive")
	case o.Max < o.Goal:
		return errors.New("max length must be >= goal length")
	case o.InputTab < 1:
		return errors.New("tab width must be positive")
	case o.OutputTab < 0:
		return errors.New("output tab width must be non-negative")
	case o.InputTab > maxSpaces:
		return fmt.Errorf("tab width must be at most %d", maxSpaces)
	case o.Center && o.Goal > maxSpaces:
		return fmt.Errorf("width to center in must be at most %d", maxSpaces)
	}
	return nil
}

// Format reads text from r until end of file and writes it, formatted, to w.
// If reading fails, the text read before the error is still written.
//
// Lengths are display columns: a wide character counts as two, a combining
// mark as none. Blanks at the ends of lines are removed, and so are control
// characters, a backspace together with the character before it. Every
// output line ends in a newline.
func Format(w io.Writer, r io.Reader, o Options) error {
	if err := o.check(); err != nil {
		return err
	}
	f := &formatter{Options: o, out: bufio.NewWriter(w), headerOK: true}
	in := bufio.NewReader(r)
	var readErr error
	for readErr == nil && f.err == nil {
		var line string
		line, readErr = in.ReadString('\n')
		text, newline := strings.CutSuffix(line, "\n")
		text = strings.TrimRight(clean(text), " \t")
		if text != "" || newline {
			f.input(text)
		}
	}
	f.endParagraph()
	if f.err == nil {
		f.err = f.out.Flush()
	}
	if f.err != nil {
		return f.err
	}
	if readErr != io.EOF {
		return readErr
	}
	return nil
}

type formatter struct {
	Options
	out *bufio.Writer
	err error // first write error; nothing is written after it

	// The paragraph being filled.
	lines   int  // input lines in it so far
	rest    int  // indentation of its output lines after the first
	started bool // its first output line has been written
	header  bool // it is a mail header

	// The output line being filled.
	words  []word
	col    int // its length
	indent int // its indentation

	headerOK bool // with -m, whether the next line can be a mail header
}

// A word is a run of characters other than space and tab.
type word struct {
	text  string
	width int
	gap   int // columns between it and the word before it
}

// input takes the next line of the input.
func (f *formatter) input(line string) {
	switch {
	case line == "":
		f.endParagraph()
		f.write("\n")
		f.headerOK = true
		return
	case f.Center:
		f.center(line)
		return
	case line[0] == '.' && !f.Dots:
		f.endParagraph()
		f.write(line, "\n")
		f.headerOK = true
		return
	}

	indent, words := f.split(line)
	switch {
	case f.Mail && f.headerOK && isHeader(line):
		f.endParagraph()
		f.header = true
		f.rest = headerIndent
	case f.header && indent > 0:
		// The continuation of a header.
	default:
		// A change of indentation begins a paragraph. With -p the change
		// from the first line to the second does not.
		if f.header || indent != f.rest && !(f.Indented && f.lines == 1) {
			f.endParagraph()
		}
		if f.lines == 0 {
			f.indent, f.col = indent, indent
		} else if f.started {
			f.indent = indent
		}
		f.rest = indent
		f.headerOK = false
	}
	f.lines++

	// Two lines meet with one space, or two after the end of a sentence.
	if n := len(f.words); n > 0 {
		words[0].gap = f.space(f.words[n-1])
	}
	for _, w := range words {
		f.add(w)
	}
}

// split measures the indentation of a line and cuts the line into words.
func (f *formatter) split(line string) (indent int, words []word) {
	col, gap := 0, 0
	for line != "" {
		switch line[0] {
		case ' ':
			col, gap, line = col+1, gap+1, line[1:]
			continue
		case '\t':
			n := f.InputTab - col%f.InputTab
			col, gap, line = col+n, gap+n, line[1:]
			continue
		}
		end := strings.IndexAny(line, " \t")
		if end < 0 {
			end = len(line)
		}
		w := word{text: line[:end], width: textWidth(line[:end]), gap: gap}
		if len(words) == 0 {
			indent, w.gap = gap, 0
		} else if f.Squeeze && !f.Center {
			w.gap = f.space(words[len(words)-1])
		}
		words = append(words, w)
		col, gap, line = col+w.width, 0, line[end:]
	}
	return indent, words
}

// space is the number of spaces to put after w: two if it ends a sentence.
func (f *formatter) space(w word) int {
	last, _ := utf8.DecodeLastRuneInString(w.text)
	if strings.ContainsRune(f.SentenceEnds, last) {
		return 2
	}
	return 1
}

// add puts a word on the current output line or on a new one. A line goes
// past the goal if that ends at least as near to it as stopping short.
//
// The rest only follows what fmt does. A line past the goal is written at
// once, unless its one word was moved there from the line before; such a
// word takes one more after it if the maximum allows. A moved word too long
// for any line keeps the indentation of the line it was moved from. And a
// line's length counts the indentation that was in force when the line
// before it ended, which with -p may since have changed. When the first line
// of an indented paragraph is long, lines are written before the second line
// is seen, with the wrong indentation: the manual page has that under BUGS.
func (f *formatter) add(w word) {
	if len(f.words) == 0 {
		f.words = append(f.words, w)
		f.col += w.width
		if f.col > f.Goal {
			f.endLine()
		}
		return
	}
	next := f.col + w.gap + w.width
	if next <= f.Goal || next <= f.Max && (f.col > f.Goal || next-f.Goal <= f.Goal-f.col) {
		f.words = append(f.words, w)
		f.col = next
		if f.col > f.Goal {
			f.endLine()
		}
		return
	}
	before := f.indent
	f.endLine()
	f.words = append(f.words, w)
	f.col += w.width
	if before+w.width > f.Max {
		f.indent = before
		f.endLine()
	}
}

// endLine writes the current output line, if there is one.
func (f *formatter) endLine() {
	if len(f.words) == 0 {
		return
	}
	indent := f.indent
	if f.OutputTab > 0 {
		f.write(strings.Repeat("\t", indent/f.OutputTab))
		indent %= f.OutputTab
	}
	f.line(indent, f.words)
	f.words = f.words[:0]
	f.started = true
	f.indent, f.col = f.rest, f.rest
}

func (f *formatter) endParagraph() {
	f.endLine()
	f.lines, f.rest, f.indent, f.col = 0, 0, 0, 0
	f.started, f.header = false, false
}

// line writes words after indent spaces.
func (f *formatter) line(indent int, words []word) {
	f.write(strings.Repeat(" ", indent))
	for i, w := range words {
		if i > 0 {
			f.write(strings.Repeat(" ", w.gap))
		}
		f.write(w.text)
	}
	f.write("\n")
}

// center writes a line centered in the goal length. It is indented with
// spaces whatever -l says, and an odd space goes on the left.
func (f *formatter) center(line string) {
	_, words := f.split(line)
	width := 0
	for _, w := range words {
		width += w.gap + w.width
	}
	f.line(max(0, (f.Goal-width+1)/2), words)
}

func (f *formatter) write(parts ...string) {
	for _, s := range parts {
		if f.err == nil {
			_, f.err = f.out.WriteString(s)
		}
	}
}

// isHeader reports whether line looks like a mail header: a name of ASCII
// letters, digits and hyphens that starts with a capital, a colon, and a
// blank. It counts as one only at the start of the text, after an empty line
// or a dot line, or after another header.
func isHeader(line string) bool {
	name, value, ok := strings.Cut(line, ":")
	if !ok || name == "" || name[0] < 'A' || name[0] > 'Z' {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !('0' <= c && c <= '9' || 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || c == '-') {
			return false
		}
	}
	return value != "" && (value[0] == ' ' || value[0] == '\t')
}

// clean removes the control characters of a line other than tabs, and with
// a backspace the character before it. Bytes that are not UTF-8 stay.
func clean(line string) string {
	isControl := func(r rune) bool { return r != '\t' && unicode.IsControl(r) }
	if strings.IndexFunc(line, isControl) < 0 {
		return line
	}
	b := make([]byte, 0, len(line))
	for line != "" {
		r, n := utf8.DecodeRuneInString(line)
		if !isControl(r) {
			b = append(b, line[:n]...)
		} else if r == '\b' {
			_, last := utf8.DecodeLastRune(b)
			b = b[:len(b)-last]
		}
		line = line[n:]
	}
	return string(b)
}

// textWidth is the number of columns s takes on the screen.
func textWidth(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] < ' ' || s[i] > '~' {
			return uniseg.StringWidth(s)
		}
	}
	return len(s)
}
