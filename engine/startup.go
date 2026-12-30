package engine

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"syscall"

	"govi/engine/buffer"
)

const maxExrcSize = 1 << 20 // 1 MiB, matching nvi ex_source.c

// IgnoreStartupQuit makes a command that quits the editor in a startup file an
// error like any other: it ends that file, is reported, and the editor starts.
// So is a startup file that cannot be read, for which nvi exits (D391).
// The iPad app asks for it. Its .exrc is in the app's private folder, so once
// it stopped every tab from opening nothing could correct it (D624).
func (e *Engine) IgnoreStartupQuit() { e.noStartupQuit = true }

var errStartupQuit = errors.New("A startup file may not quit the editor on this device")

// runStartupScript runs the commands of one startup source -- EXINIT, NEXINIT
// or an exrc file -- before any file has been read in. As in nvi (ex/ex_init.c
// ex_run_str / ex_run_file, then ex_cmd), the first command that fails ends the
// source: its later lines do not run. The error is reported as
// "name, line: message" (msgq's if_name prefix), followed, when more commands
// were left, by "Ex command failed: pending commands discarded" (ex/ex.c
// ex_cmd). An error in a file the source reads with :so names only that file
// and its line. The messages are kept for the host to show before the first screen
// with "Press Enter to continue" (see TakeStartupOutput). A carriage return is
// part of the line, as in nvi, so a CRLF file fails on its first command.
//
// A command may edit a file (:e, :n, :tag; D388): it becomes the first file,
// and the commands after it, and the later sources, run on it.
func (e *Engine) runStartupScript(name, text string) error {
	e.startup = true
	e.noFileYet = !e.startupFile
	oldName, oldLine := e.ifName, e.ifLine
	defer func() {
		e.startup, e.noFileYet = false, false
		e.ifName, e.ifLine = oldName, oldLine
	}()

	lines := strings.Split(text, "\n")
	for i, next := 0, 0; i < len(lines); i = next {
		var line string
		line, next = commandLines(lines, i)
		if line == "" || strings.HasPrefix(line, "\"") {
			continue
		}
		// The place of a message a command gives without failing (a :!
		// utility's exit status), as for a :source'd file.
		e.ifName, e.ifLine = name, i+1
		// statusMsg is set again only by a file this command enters,
		// so a message with the same words (govi's write message, D193)
		// is not taken for the status line (flushStartupMsg).
		status := e.statusMsg
		e.statusMsg = ""
		if e.scr.msg == status {
			e.scr.msg, e.scr.msgKind = "", MsgNone
		}
		e.countLines = true
		err := e.exExecute(line)
		if e.quit && e.noStartupQuit {
			e.quit, err = false, errStartupQuit
		}
		// What the command left on the message line was written on
		// nvi's ex screen as it was made, before a failure's report
		// (D427).
		e.flushStartupMsg()
		if e.statusMsg == "" {
			e.statusMsg = status
		} else {
			e.startSwitch = true // the command entered a file (D357)
		}
		if s := e.scr; s.msg == "" && e.statusMsg != "" {
			s.msg, s.msgKind = e.statusMsg, MsgInfo
		}
		if err != nil && err != errSilent {
			if strings.TrimSpace(strings.Join(lines[next:], "")) != "" {
				err = e.withDiscard(err)
			}
			if errors.Is(err, errInterrupted) {
				if m := intrDiscardMsg(err, name, e.ifLine); m != "" {
					e.startupError(m)
				}
				// Taken here, so that it stops nothing else.
				e.startupCmdIntr = startupIntrSeen
				e.clearInterrupt()
				return nil
			}
			var se *SourceError
			sourced := errors.As(err, &se) // has the file's place already
			for j, m := range strings.Split(err.Error(), "\n") {
				if m == "" {
					continue // errQuiet: the command failed with no message
				}
				if j == 0 && msgKindOf(err) == MsgInfo {
					// msgq puts the place, and the inverse video, only
					// on an M_ERR message ("The tags stack is empty"
					// has neither; D390).
					e.startupOut, e.startupInv = appendMsg(e.startupOut, e.startupInv, m, MsgInfo)
					continue
				}
				if !sourced {
					m = msgAt(name, e.ifLine, m)
				}
				e.startupError(m)
			}
			return nil
		}
		if e.quit {
			return nil
		}
	}
	return nil
}

// msgAt puts nvi msgq's "name, line: " prefix (the source a command came
// from) on message m. A system error (M_SYSERR, "Error: name: reason") keeps
// its "Error: " in front: msgq writes that before the place (common/msg.c),
// so it reads "Error: EXINIT, 1: nonexist: No such file or directory" (D390).
func msgAt(name string, line int, m string) string {
	if rest, ok := strings.CutPrefix(m, "Error: "); ok {
		return fmt.Sprintf("Error: %s, %d: %s", name, line, rest)
	}
	return fmt.Sprintf("%s, %d: %s", name, line, m)
}

// errNoFileYet is nvi's EXM_NOFILEYET with no command name (ex/ex_util.c).
var errNoFileYet = errors.New("Command failed, no file read in yet.")

// needFileYet is nvi's check for a command run before any file has been read
// in (the startup sources; sp->ep == NULL). Any address fails with "Command
// failed, no file read in yet." (ex/ex.c ex_badaddr, and the db layer's
// EXM_NOFILEYET for a mark or a search), and so does a command whose default
// address is looked up in the file: a one-address command that may take
// line 0 (E_ADDR1 with E_ADDR_ZERODEF: db_last), and :copy, :move, :t and
// ^D. A whole-file default (:w) is 0,0 with no file (ex/ex.c). A command
// that works on the file's text otherwise fails with "The X command requires
// that a file have already been read in" (ex/ex.h NEEDFILE, or its default
// address 0: ex_badaddr A_ZERO). :& and :~ look for the previous
// substitution first.
func (e *Engine) needFileYet(c *exCmd) error {
	if !e.noFileYet {
		return nil
	}
	if c.addrCount > 0 {
		return errNoFileYet
	}
	if c.def == nil {
		return nil
	}
	name := c.def.full
	switch name {
	case "substitute":
		name = "s"
	case "vglobal":
		name = "v"
	case "&":
		if e.scr.lastSubstRE == "" {
			return errors.New("No previous regular expression")
		}
	case "~":
		if e.scr.lastPattern == "" {
			return errors.New("No previous regular expression")
		}
	case "copy", "move", "t", "\x04":
		return errNoFileYet
	}
	if c.def.addr&addrZeroDef != 0 && c.def.addr&addr1 != 0 {
		return errNoFileYet
	}
	if needFileCmds[c.def.full] {
		return fmt.Errorf("The %s command requires that a file have already been read in", name)
	}
	return nil
}

// needFileCmds are the commands whose nvi handlers start with NEEDFILE.
var needFileCmds = map[string]bool{
	"append": true, "insert": true, "change": true, "global": true, "vglobal": true,
	"put": true, "k": true, "mark": true, "delete": true, "=": true, "yank": true,
	"file": true, "join": true, "move": true, "copy": true, "t": true,
	"preserve": true, "print": true, "list": true, "number": true, "#": true,
	"<": true, ">": true, "substitute": true, "&": true, "~": true,
	"write": true, "wq": true, "wn": true, "xit": true, "@": true,
}

// rcLine drops the blanks in front of a line of a startup or :source file.
// Those at its end belong to the command, as they do on a typed line: a map's
// text keeps them, and "set filec=\<Tab>" needs its last character (D627). A <carriage-return> stays too, so a CR-LF file
// fails as in nvi (D183, D137), and "map x :s/a/b/^V^M" keeps its
// <carriage-return> (D160).
func rcLine(raw string) string { return strings.TrimLeft(raw, " \t") }

// maxSourceDepth bounds :source nesting. nvi has no limit -- a file that
// sources itself with no error to stop it loops until interrupted -- but govi
// runs nested files recursively, so an unbounded chain would overflow the Go
// stack and kill the editor (losing the buffer) instead.
const maxSourceDepth = 1000

// SourceError is a command failure inside a :source'd file. Its text carries the
// file name and line, as nvi's msgq prefixes messages with if_name/if_lno while
// a file is being sourced ("s.ex, 2: The bogus command is unknown").
type SourceError struct {
	File string
	Line int
	Err  error
}

func (e *SourceError) Error() string {
	// Each message of the error gets the place (a failure that discarded
	// the rest of the file is two messages), but msgq puts none on an
	// M_INFO one ("The tags stack is empty"; D390).
	var msgs []string
	for i, m := range strings.Split(e.Err.Error(), "\n") {
		switch {
		case m == "": // errQuiet: a failure with no message
		case i == 0 && msgKindOf(e.Err) == MsgInfo:
			msgs = append(msgs, m)
		default:
			msgs = append(msgs, msgAt(e.File, e.Line, m))
		}
	}
	return strings.Join(msgs, "\n")
}
func (e *SourceError) Unwrap() error { return e.Err }

// exSource implements :so[urce] file (nvi ex_source.c; ex_cmd.c:331 syntax
// "f1r"): no address, exactly one file name after %/#/~ expansion. The file's
// commands run as if typed, and the first failing command ends the file and
// everything still pending: nvi queues the file with ex_run_str
// (ex_init.c:271) and, on an error, ex_cmd discards every pending command
// (ex.c:1596 "Ex command failed: pending commands discarded"), so the later
// lines of the file -- and of any file that sourced it -- never run.
func (e *Engine) exSource(c *exCmd) error {
	const usage = "Usage: so[urce] file"
	if c.addrCount > 0 {
		return errors.New(usage) // ex.c:927 an address on a no-address command
	}
	arg := trimExBlanks(c.arg)
	if arg == "" {
		return errors.New(usage)
	}
	names, err := e.expandFileArgs(arg)
	if err != nil {
		return err
	}
	if len(names) != 1 {
		return errors.New(usage)
	}
	name := names[0]
	if e.sourcing >= maxSourceDepth {
		return fmt.Errorf("%s: too many nested source commands", name)
	}
	data, err := readExScript(e.resolvePath(name), name)
	if err != nil {
		return err
	}

	e.sourcing++
	return e.sourceRun(name, strings.Split(data, "\n"), 0, e.ifName, e.ifLine)
}

// readExScript reads a file of ex commands as nvi's ex_source does, for
// :source and the startup files alike (ex_run_file calls ex_source): open
// it, fstat the open file, refuse one over a megabyte with ENOMEM, then read
// st_size bytes and no more. A short read, or a failed one -- a directory --
// is EIO. So a device or a FIFO, whose size is 0, is an empty script however
// much it could give. Every failure is an M_SYSERR naming the file as shown.
func readExScript(path, shown string) (string, error) {
	sysErr := func(err error) error {
		return fmt.Errorf("Error: %s: %s", shown, sysErrText(err))
	}
	// Without waiting for a FIFO's writer: its size is 0 either way.
	f, err := buffer.OpenNonblock(path)
	if err != nil {
		return "", fileSysErr(shown, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", fileSysErr(shown, err)
	}
	if info.Size() > maxExrcSize {
		return "", sysErr(syscall.ENOMEM)
	}
	buf := make([]byte, info.Size())
	if _, err := io.ReadFull(f, buf); err != nil {
		return "", sysErr(syscall.EIO) // ex_source.c: len != st_size
	}
	return string(buf), nil
}

// sourceRun runs the lines of a sourced file from the i'th on. A line that
// waits for :s///c answers stops the run, which goes on when the session is
// over: nvi reads the answers inside the command. oldName and oldLine are
// the place to go back to when the file is done.
func (e *Engine) sourceRun(name string, lines []string, i int, oldName string, oldLine int) error {
	done := func(err error) error {
		e.sourcing--
		e.ifName, e.ifLine = oldName, oldLine
		return err
	}
	fail := func(lno int, err error) error {
		if e.pageQuit() {
			e.pages.discarded = true // the rest of the file, with a bell
		}
		var se *SourceError
		var q confirmQuitErr
		switch {
		case errors.As(err, &q):
			return withDiscard(err) // q at a question: as an interrupt
		case errors.Is(err, errInterrupted) && !e.startup && !e.inStartupCmd && !e.exPrompting():
			return e.withDiscard(err)
		case errors.As(err, &se) || err == errSilent:
			return err // already located in a nested file, or no message
		}
		// The rest of the file, and whatever sourced it, is discarded.
		return &SourceError{File: name, Line: lno, Err: e.withDiscard(err)}
	}
	ran := false
	for next := i; i < len(lines); i = next {
		var line string
		line, next = commandLines(lines, i)
		if line == "" || strings.HasPrefix(line, "\"") {
			continue
		}
		if ran {
			// What the last line said is shown too, as after a '|' (D127).
			if err := e.keepBarMsg(); err != nil {
				return done(err)
			}
		}
		ran = true
		e.ifName, e.ifLine = name, i+1
		e.countLines = true
		err := e.exExecute(line)
		if sc := e.scr.subConfirm; sc != nil {
			lno, next := e.ifLine, next // the answers change e.ifLine
			sc.then = append(sc.then, func(err error) error {
				if err != nil {
					return done(fail(lno, err))
				}
				if err := e.keepBarMsg(); err != nil {
					return done(err)
				}
				return e.sourceRun(name, lines, next, oldName, oldLine)
			})
			return nil
		}
		if err != nil {
			return done(fail(e.ifLine, err))
		}
		if e.Interrupted() {
			return done(fail(e.ifLine, errInterrupted)) // ex.c:1384 an interrupt acts as an error
		}
		if e.quit {
			return done(nil)
		}
	}
	return done(nil)
}

// fileSysErr is nvi's M_SYSERR report about a file (common/msg.c msgq_str
// with M_SYSERR): "Error: name: reason", naming the file as the user gave it.
// An operating-system error carries the path the system call used (an
// absolute path, or the temp file of an atomic write); only its errno text is
// kept. Any other error (an interrupt, a message already in nvi's words) is
// returned as it is.
func fileSysErr(name string, err error) error {
	// No private copy of the file could be made to edit (see
	// buffer.NewPagedFile): nvi's failure to make its temporary file
	// (common/exf.c file_init, "237|Unable to create temporary file").
	var sne *buffer.SnapshotError
	if errors.As(err, &sne) {
		return fmt.Errorf("Error: Unable to create temporary file: %s", sysErrText(unwrapSys(sne.Err)))
	}
	var pe *fs.PathError
	var le *os.LinkError
	var se *os.SyscallError
	switch {
	case errors.As(err, &pe):
		err = pe.Err
	case errors.As(err, &le):
		err = le.Err
	case errors.As(err, &se):
		err = se.Err
	default:
		return err
	}
	return fmt.Errorf("Error: %s: %s", name, sysErrText(err))
}

// sysErrText renders a system error the way strerror(3) does for nvi's
// M_SYSERR messages: Go's errno text with its first letter capitalized.
func sysErrText(err error) string {
	s := err.Error()
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// unwrapSys strips a path or syscall wrapper from err, leaving its errno.
func unwrapSys(err error) error {
	var pe *fs.PathError
	var se *os.SyscallError
	switch {
	case errors.As(err, &pe):
		return pe.Err
	case errors.As(err, &se):
		return se.Err
	}
	return err
}

// snapshotDirs are the directories where the private snapshot of a file
// being opened may be made (buffer.NewPagedFile): the directory option, where
// nvi keeps its temporary files, then the system's temporary directory.
func (e *Engine) snapshotDirs(s *screen) []string {
	return []string{s.opts.Str("directory"), os.TempDir()}
}
