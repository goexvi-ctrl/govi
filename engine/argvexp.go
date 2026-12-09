package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

// expandFileArgs expands a file-name argument the way nvi's argv_exp2 does
// (ex/ex_argv.c): first %/# filename substitution (argv_fexp), then shell word
// expansion. It returns the resulting list of file names.
//
// Mirroring nvi: after substitution the string is scanned for the first
// `shellmeta` character. With none, the argument is split on blanks
// (argv_exp3: space and tab only). A bare trailing '*' (the only metacharacter, last in the string)
// triggers internal filename-prefix completion (argv_lexp). Any other
// metacharacter forks the user's shell to expand it (argv_sexp). A failed or
// empty expansion reports nvi's "Shell expansion failed".
func (e *Engine) expandFileArgs(arg string) ([]string, error) {
	// %/# substitution, identical to argv_fexp's filename characters.
	expanded, err := e.expandShellNames(arg)
	if err != nil {
		return nil, err
	}

	// Find the first shellmeta character (nvi's metacharacter scan).
	// With no shell (or no shellmeta) nothing is expanded: the argument
	// is only split on blanks (nvi argv_exp2 opts_empty, D365).
	meta := e.scr.opts.Str("shellmeta")
	rs := []rune(expanded)
	metaIdx := -1
	if meta != "" && !e.noShell() {
		for i, r := range rs {
			if strings.ContainsRune(meta, r) {
				metaIdx = i
				break
			}
		}
	}

	switch {
	case metaIdx < 0:
		// No metacharacters: split on blanks (argv_exp3).
		return splitExBlanks(expanded), nil
	case len(rs)-metaIdx == 1 && rs[metaIdx] == '*':
		// A single trailing '*': internal prefix completion (argv_lexp).
		return e.globPrefix(string(rs[:metaIdx]))
	default:
		// Anything else: fork the shell to expand it (argv_sexp).
		return e.shellExpand(expanded)
	}
}

// globPrefix implements nvi's argv_lexp: return every file in the prefix's
// directory whose name begins with the prefix's final component, sorted. With no
// final component (the prefix ends in '/', or is empty) it lists the directory,
// skipping dot files, exactly as nvi does. An empty result is an error.
func (e *Engine) globPrefix(prefix string) ([]string, error) {
	dir, base := ".", prefix
	prependDir := false
	if i := strings.LastIndex(prefix, "/"); i >= 0 {
		prependDir = true
		if i == 0 {
			dir = "/"
		} else {
			dir = prefix[:i]
		}
		base = prefix[i+1:]
	}
	entries, err := os.ReadDir(e.resolvePath(dir))
	if err != nil {
		return nil, err
	}
	var matches []string
	for _, ent := range entries {
		n := ent.Name()
		if base == "" {
			if strings.HasPrefix(n, ".") {
				continue
			}
		} else if !strings.HasPrefix(n, base) {
			continue
		}
		switch {
		case !prependDir:
			matches = append(matches, n)
		case dir == "/":
			matches = append(matches, "/"+n)
		default:
			matches = append(matches, dir+"/"+n)
		}
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("Shell expansion failed")
	}
	sort.Strings(matches)
	return matches, nil
}

// shellExpand implements nvi's argv_sexp: run "echo <pattern>" through the user's
// shell (the `shell` option, defaulted from $SHELL), capturing standard output
// only -- standard error is discarded, as historic vi did, since unmatched
// patterns produce noise. One trailing newline or carriage return is
// dropped (argv_sexp), then the output is split on blanks. An embedded
// newline stays inside a word. A shell failure, or output that is empty
// or only blanks, reports "Shell expansion failed", so behavior tracks
// whatever the user's shell does with an unmatched pattern.
func (e *Engine) shellExpand(pattern string) ([]string, error) {
	if e.scr.opts.Bool("secure") {
		return nil, fmt.Errorf("Shell expansions not supported when the secure edit option is set")
	}
	out, err := e.runShellStdout("echo " + pattern)
	if errors.Is(err, errInterrupted) {
		// vi drops nvi's messages for the killed shell while the interrupt
		// is set: only "Interrupted" shows (D446). Ex shows argv_sexp's:
		// the read of the shell's output fails (EINTR), proc_wait says how
		// the shell ended -- a signal only, its exit status is not
		// reported for an expansion -- and the expansion fails (D458).
		e.intrUnseen = true
		if e.intrMessages() {
			sh := filepath.Base(e.shellProg())
			e.exEchoMsg(e.placeMsg("I/O error: "+sh), MsgError)
			out, werr, ok := intrResult(err)
			if _, _, sig := killedBySignal(werr); ok && sig {
				e.exEchoMsg(e.placeMsg(bangErrorMsg(sh, werr)), MsgError)
			}
			if !ok || utilityFailed(werr) || len(shellArgv(out)) == 0 {
				e.exEchoMsg(e.placeMsg("Shell expansion failed"), MsgError)
			}
		}
		return nil, err
	}
	if err != nil {
		return nil, fmt.Errorf("Shell expansion failed")
	}
	fields := shellArgv(out)
	if len(fields) == 0 {
		return nil, fmt.Errorf("Shell expansion failed")
	}
	return fields, nil
}

// isExBlank reports nvi's blank test on this build (common/key.h ISBLANK,
// ex/ex_argv.c argv_exp3). USE_WIDECHAR is off, so the test is C isblank on
// a byte: space and tab, in the C locale and in en_US.UTF-8. A Unicode
// space (U+0085, U+00A0, U+2028, U+3000, ...) is not a blank, and neither
// is form feed or vertical tab. nvi does not use isspace, which is true
// for vertical tab.
func isExBlank(r rune) bool { return r == ' ' || r == '\t' }

// splitExBlanks splits s the way argv_exp3 does. Leading and trailing
// blanks drop, and a run of blanks is one separator. Every other
// character, including a Unicode space, stays inside a word. Empty input
// and blank-only input return nil, like strings.Fields.
func splitExBlanks(s string) []string {
	var out []string
	i := 0
	for i < len(s) {
		for i < len(s) && isExBlank(rune(s[i])) {
			i++
		}
		if i >= len(s) {
			break
		}
		start := i
		for i < len(s) && !isExBlank(rune(s[i])) {
			i++
		}
		out = append(out, s[start:i])
	}
	return out
}

// trimExBlanks drops leading and trailing blanks only (nvi ISBLANK).
func trimExBlanks(s string) string { return strings.Trim(s, " \t") }

// shellArgv is argv_sexp's output turned into words: drop exactly one
// trailing '\n' or '\r', then split on blanks. An embedded newline is
// part of a word, not a separator. Output that is empty or only blanks
// returns nil ("Shell expansion failed").
func shellArgv(out string) []string {
	if n := len(out); n > 0 && (out[n-1] == '\n' || out[n-1] == '\r') {
		out = out[:n-1]
	}
	return splitExBlanks(out)
}

// isExSpace is C isspace on an ASCII byte (space, tab, LF, VT, FF, CR).
// It is the :cs subcommand split (ex/ex_cscope.c isspace), not the file
// name split. A rune U+00A0 is not a separator: this build's command
// text is bytes, and splitting a UTF-8 sequence on the 0xA0 byte would
// cut the character in half. In en_US.UTF-8 isspace(0xA0) is true; govi
// does not imitate that.
func isExSpace(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\v', '\f', '\r':
		return true
	}
	return false
}

// trimExSpaceLeft drops leading C isspace. A leading Unicode space stays.
func trimExSpaceLeft(s string) string {
	i := 0
	for i < len(s) && isExSpace(rune(s[i])) {
		i++
	}
	return s[i:]
}

// trimExSpaceRight drops trailing C isspace and Unicode spaces. nvi's
// atoi (cscope kill) stops at the first non-digit, so a trailing space
// of either kind does not change the number. A trailing letter does,
// and this trim leaves it.
func trimExSpaceRight(s string) string {
	return strings.TrimRightFunc(s, unicode.IsSpace)
}
