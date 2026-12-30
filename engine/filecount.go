package engine

import (
	"fmt"
	"regexp"
	"strings"
)

// The number of files to edit (nvi SC_STATUS_CNT, common/msg.c msgq_status).
// A new argument list -- the start of the editor, :n and :N with file names,
// :rewind -- marks its screen, and the next status line of that screen says
// "f: 3 files to edit: ...", once (D540).
//
// nvi builds the status line of a file entry only when it shows it, after the
// rest of the '|' line; govi builds it when the file is entered. So the mark
// stays until the next command (settleFileCount), and a :f on the same line
// takes the count from the line still to come (takeFileCount).

// fileCountText is the count for a file-entry line of s about to be shown,
// with its separator, or "".
func (e *Engine) fileCountText(s *screen) string {
	if !e.inCommandLine() {
		e.settleFileCount()
	}
	if !s.showFileCount && !s.startFileCount || len(s.argv) == 0 {
		return ""
	}
	// A silent session shows no such line, so its first :f has the count.
	s.fileCountShown = !(e.batch || e.exSilent || e.silent)
	return s.fileCount()
}

// takeFileCount is the count for a :f or ^G line, which is shown at once.
func (e *Engine) takeFileCount(s *screen) string {
	if !e.inCommandLine() {
		e.settleFileCount()
	}
	if e.startup || e.inStartupCmd {
		// nvi's main marks the screen after the startup commands, so the
		// first screen's status line has the count whatever they showed.
		if !s.showFileCount || len(s.argv) == 0 {
			return ""
		}
		s.showFileCount = false
		return s.fileCount()
	}
	if !s.showFileCount && !s.startFileCount || len(s.argv) == 0 {
		return ""
	}
	n := s.fileCount()
	if s.fileCountShown && s == e.scr && e.statusMsg != "" {
		// The entry line of this command line comes later, without it.
		waiting := s.msg == e.statusMsg
		e.statusMsg = strings.Replace(e.statusMsg, s.statusName()+": "+n, s.statusName()+": ", 1)
		if waiting {
			s.msg = e.statusMsg
		}
	}
	s.showFileCount, s.startFileCount, s.fileCountShown = false, false, false
	return n
}

// fileCount is "N files to edit: ", or "" for a list of one file.
func (s *screen) fileCount() string {
	if len(s.argv) < 2 {
		return ""
	}
	return fmt.Sprintf("%d files to edit: ", len(s.argv))
}

// settleFileCount forgets the counts that have been shown. It runs when the
// next command begins.
func (e *Engine) settleFileCount() {
	for _, l := range [][]*screen{e.screens, e.bg} {
		for _, s := range l {
			if s.fileCountShown {
				s.showFileCount, s.startFileCount, s.fileCountShown = false, false, false
			}
		}
	}
}

// inCommandLine reports whether an ex command line, or a startup command, is
// running: a file-entry line is shown after the rest of it.
func (e *Engine) inCommandLine() bool {
	return e.inColon || e.exLineMode || e.startup || e.inStartupCmd
}

// fileCountRE is the count at the start of what follows the file name.
var fileCountRE = regexp.MustCompile(`^\d+ files to edit: `)

// addFileCount puts the count in the waiting entry line of a file that was
// entered before its argument list was set, in place of the count of an
// earlier list.
func (e *Engine) addFileCount(s *screen) {
	pre := s.statusName() + ": "
	rest, ok := strings.CutPrefix(s.msg, pre)
	if !ok {
		return
	}
	line := pre + e.fileCountText(s) + fileCountRE.ReplaceAllString(rest, "")
	if s.msg == e.statusMsg {
		e.statusMsg = line
	}
	s.msg = line
}
