//go:build unix

package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

const (
	pathSysExrc = "/etc/vi.exrc"
	pathNexrc   = ".nexrc"
	pathExrc    = ".exrc"
)

type exrcVerdict int

const (
	exrcNoExist exrcVerdict = iota
	exrcNoPerm
	exrcOK
)

type fileID struct {
	dev uint64
	ino uint64
	ok  bool
}

func statID(info os.FileInfo) fileID {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fileID{}
	}
	return fileID{dev: uint64(st.Dev), ino: st.Ino, ok: true}
}

// LoadStartup reads nvi startup information before the file to edit is opened.
// Order: /etc/vi.exrc; NEXINIT or EXINIT; $HOME/.nexrc or .exrc; ./.nexrc or
// .exrc when the exrc option is set. See nvi "Startup Information" (ex_init.c).
func (e *Engine) LoadStartup() error {
	defer e.noteStartOpts() // what the startup files gave, for :gui
	ctx := e.launchCtx
	if ctx.Silent {
		return nil
	}

	var homeID fileID

	sysPath := pathSysExrc
	if ctx.SysExrc != "" {
		sysPath = ctx.SysExrc
	}
	if _, _, err := e.tryStartupFile(sysPath, true, false); err != nil {
		return err
	}

	// A variable that is set counts even when its value is empty, as in
	// nvi (ex/ex_init.c: getenv() != NULL): NEXINIT="" turns off EXINIT
	// and the home startup files (D399).
	nexinit, haveNexinit := os.LookupEnv("NEXINIT")
	if ctx.Nexinit != "" {
		nexinit, haveNexinit = ctx.Nexinit, true
	}
	exinit, haveExinit := os.LookupEnv("EXINIT")
	if ctx.Exinit != "" {
		exinit, haveExinit = ctx.Exinit, true
	}

	if haveNexinit {
		if err := e.runStartupScript("NEXINIT", nexinit); err != nil {
			return err
		}
	} else if haveExinit {
		if err := e.runStartupScript("EXINIT", exinit); err != nil {
			return err
		}
	} else if ctx.HomeExrc != "" {
		v, info, err := e.tryStartupFile(ctx.HomeExrc, false, true)
		if err != nil {
			return err
		}
		if v == exrcOK {
			homeID = statID(info)
		}
	} else if home, err := os.UserHomeDir(); err == nil && home != "" {
		nex := filepath.Join(home, pathNexrc)
		v, info, err := e.tryStartupFile(nex, false, true)
		if err != nil {
			return err
		}
		switch v {
		case exrcOK:
			homeID = statID(info)
		case exrcNoExist:
			ex := filepath.Join(home, pathExrc)
			v, info, err = e.tryStartupFile(ex, false, true)
			if err != nil {
				return err
			}
			if v == exrcOK {
				homeID = statID(info)
			}
		}
	}

	if e.quit {
		return nil
	}

	if !e.scr.opts.Bool("exrc") {
		return nil
	}

	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	if ctx.Cwd != "" {
		cwd = ctx.Cwd
	}

	// nvi ex/ex_init.c: the local file is not read when it is the home
	// file (the same device and inode), as when vi is started in $HOME;
	// historic vi read it twice (D387). The test is made before the file is
	// run, and a skipped .nexrc still keeps .exrc from being read.
	v, _, err := e.tryStartupFileAs(filepath.Join(cwd, pathNexrc), pathNexrc, false, false, homeID)
	if err != nil {
		return err
	}
	if v == exrcNoExist {
		if _, _, err := e.tryStartupFileAs(filepath.Join(cwd, pathExrc), pathExrc, false, false, homeID); err != nil {
			return err
		}
	}
	return nil
}

func sameStartupFile(home fileID, local os.FileInfo) bool {
	if !home.ok {
		return false
	}
	id := statID(local)
	return id.ok && id.dev == home.dev && id.ino == home.ino
}

func (e *Engine) tryStartupFile(path string, rootOwn, rootID bool) (exrcVerdict, os.FileInfo, error) {
	return e.tryStartupFileAs(path, path, rootOwn, rootID, fileID{})
}

// tryStartupFileAs is tryStartupFile with the name its error messages show:
// nvi names the local startup files as it opened them, ".nexrc" or ".exrc".
// A file that is skip (the home startup file already read) is found but not
// run.
func (e *Engine) tryStartupFileAs(path, shown string, rootOwn, rootID bool, skip fileID) (exrcVerdict, os.FileInfo, error) {
	v, info, err := exrcAllowed(path, rootOwn, rootID)
	if err != nil {
		return exrcNoPerm, nil, err
	}
	if v != exrcOK {
		if v == exrcNoPerm && info != nil {
			// nvi exrc_isok reports a refused file with msgq, so it is
			// shown with the startup output before the first screen.
			e.startupError(exrcDenial(path, info, rootOwn, rootID))
		}
		return v, info, nil
	}
	if sameStartupFile(skip, info) {
		return exrcOK, info, nil
	}
	// nvi ex_run_file -> ex_source: a file that is there but cannot be
	// read is an M_SYSERR naming it as opened (".exrc", or the home file's
	// path), and the editor exits (D391).
	data, err := readExScript(path, shown)
	if err != nil {
		if e.noStartupQuit {
			e.startupError(err.Error())
			return exrcNoPerm, info, nil
		}
		return exrcNoPerm, info, err
	}
	if err := e.runStartupScript(shown, data); err != nil {
		return exrcNoPerm, info, err
	}
	return exrcOK, info, nil
}

func exrcAllowed(path string, rootOwn, rootID bool) (exrcVerdict, os.FileInfo, error) {
	info, err := os.Stat(path)
	if err != nil {
		// nvi exrc_isok: a file stat(2) cannot reach is taken as not
		// there, whatever the reason.
		return exrcNoExist, nil, nil
	}
	if exrcOwnerOK(info, rootOwn, rootID) && info.Mode().Perm()&0022 == 0 {
		return exrcOK, info, nil
	}
	return exrcNoPerm, info, nil
}

// exrcOwnerOK is nvi exrc_isok's ownership test.
func exrcOwnerOK(info os.FileInfo, rootOwn, rootID bool) bool {
	euid := os.Geteuid()
	uid := fileUID(info)
	return (rootOwn && uid == 0) || (rootID && euid == 0) || int(uid) == euid
}

func fileUID(info os.FileInfo) uint32 {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return ^uint32(0)
	}
	return st.Uid
}

// exrcDenial is nvi exrc_isok's message for a startup file it will not
// read. The path is the one opened: nvi names a local file by the current
// directory and its name, which is the path govi opens it by. Like any
// message it has no program-name prefix.
func exrcDenial(path string, info os.FileInfo, rootOwn, rootID bool) string {
	switch {
	case exrcOwnerOK(info, rootOwn, rootID):
		return fmt.Sprintf("%s: not sourced: writeable by a user other than the owner", path)
	case rootOwn:
		return fmt.Sprintf("%s: not sourced: not owned by you or root", path)
	default:
		return fmt.Sprintf("%s: not sourced: not owned by you", path)
	}
}
