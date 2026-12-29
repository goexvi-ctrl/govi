package engine

import "strings"

// An ex command can go on in the next line: a backslash before the <newline>
// quotes it in the replacement of a :s and in the commands of a :g or :v (and
// of a :!), and in a file of commands a ^V does for the others. nvi parses a
// file as one text (ex/ex.c ex_cmd), and reads the lines of a script and of ex
// mode so that a line ending in a backslash takes in the next one (ex/ex_txt.c
// TXT_BACKSLASH). Whether the <newline> is quoted is the parser's business:
// after "2p\" it still ends the command (D543).

// commandLines returns the command at line i of a file of commands, with the
// lines it may go on in, and the index of the line after those.
func commandLines(lines []string, i int) (cmd string, next int) {
	cmd, next = rcLine(lines[i]), i+1
	if cmd == "" || cmd[0] == '"' || next == len(lines) || !quotesNewline(lines[i]) {
		return cmd, next
	}
	for next < len(lines) && quotesNewline(lines[next-1]) {
		next++
	}
	return strings.TrimLeft(strings.Join(lines[i:next], "\n"), " \t"), next
}

// quotesNewline reports whether line ends in a backslash or in a ^V that is
// not itself quoted.
func quotesNewline(line string) bool {
	n := len(line) - len(strings.TrimRight(line, "\x16"))
	return n%2 == 1 || strings.HasSuffix(line, "\\")
}

// ExLineContinues reports whether line, read at the ex prompt or from a
// script, goes on in the next line, which the host then reads with no prompt
// and appends after a <newline>. The text of an a, i or c and the answer to a
// :s///c question do not.
func (e *Engine) ExLineContinues(line string) bool {
	return strings.HasSuffix(line, "\\") && !e.ExCollecting() && !e.ExConfirming()
}

// skipExLines takes the empty lines and the comment lines off the front of
// line, when more lines follow them.
func skipExLines(line string) string {
	for {
		cmd := strings.TrimLeft(line, " \t:")
		if cmd == "" || cmd[0] != '\n' && cmd[0] != '"' {
			return line
		}
		_, rest, more := strings.Cut(cmd, "\n")
		if !more {
			return line
		}
		line = rest
	}
}
