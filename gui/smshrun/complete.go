package smshrun

import (
	"strings"
	"time"
	"unicode"

	"github.com/goexvi-ctrl/smsh/shell"
	"github.com/goexvi-ctrl/smsh/shell/textfmt"
)

// Complete returns what a tab can add to line, the text up to the cursor. It
// returns nothing while a command is running.
//
// It reads directories, and one on a server or in iCloud can keep it waiting.
// After wait it gives up, and the session is Running until the directory has
// been read.
func (s *Session) Complete(line string, wait time.Duration) shell.Completion {
	result := make(chan shell.Completion, 1)
	await(s.start(func(*shell.IO) bool {
		// Nothing else would catch it here, and it would end GoVi.
		defer func() { _ = recover() }()
		result <- s.repl.Complete(line)
		return false
	}), wait)
	select {
	case c := <-result:
		return c
	default:
		return shell.Completion{}
	}
}

// Columns lays names out as ls does at a terminal, in as many columns as fit
// in width, sorted downwards. Every line ends in a newline.
func Columns(names []string, width int) string {
	const gap = 2
	shown := make([]string, len(names))
	widest := 0
	for i, name := range names {
		shown[i] = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return '?'
			}
			return r
		}, name)
		widest = max(widest, textfmt.Width(shown[i]))
	}
	cols := max(1, (width+gap)/(widest+gap))
	rows := (len(shown) + cols - 1) / cols
	var b strings.Builder
	for row := range rows {
		for i := row; i < len(shown); i += rows {
			b.WriteString(shown[i])
			if i+rows < len(shown) {
				b.WriteString(strings.Repeat(" ", widest+gap-textfmt.Width(shown[i])))
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}
