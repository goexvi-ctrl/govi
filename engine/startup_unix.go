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

	nexinit := os.Getenv("NEXINIT")
	if ctx.Nexinit != "" {
		nexinit = ctx.Nexinit
	}
	exinit := os.Getenv("EXINIT")
	if ctx.Exinit != "" {
		exinit = ctx.Exinit
	}

	if nexinit != "" {
		if err := e.runStartupScript("NEXINIT", nexinit); err != nil {
			return err
		}
	} else if exinit != "" {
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

	v, info, err := e.tryStartupFileAs(filepath.Join(cwd, pathNexrc), pathNexrc, false, false)
	if err != nil {
		return err
	}
	switch v {
	case exrcNoExist:
		v, info, err = e.tryStartupFileAs(filepath.Join(cwd, pathExrc), pathExrc, false, false)
		if err != nil {
			return err
		}
		if v == exrcOK && sameStartupFile(homeID, info) {
			return nil
		}
	case exrcOK:
		if sameStartupFile(homeID, info) {
			return nil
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
	return e.tryStartupFileAs(path, path, rootOwn, rootID)
}

// tryStartupFileAs is tryStartupFile with the name its error messages show:
// nvi names the local startup files as it opened them, ".nexrc" or ".exrc".
func (e *Engine) tryStartupFileAs(path, shown string, rootOwn, rootID bool) (exrcVerdict, os.FileInfo, error) {
	v, info, err := exrcAllowed(path, rootOwn, rootID)
	if err != nil {
		return exrcNoPerm, nil, err
	}
	if v != exrcOK {
		if v == exrcNoPerm && info != nil {
			// nvi exrc_isok reports a refused file with msgq, so it is
			// shown with the startup output before the first screen.
			e.startupOut = append(e.startupOut, exrcDenial(path, info, rootOwn, rootID))
		}
		return v, info, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return exrcNoPerm, info, fmt.Errorf("%s: %w", path, err)
	}
	if len(data) > maxExrcSize {
		return exrcNoPerm, info, fmt.Errorf("%s: file too large", path)
	}
	if err := e.runStartupScript(shown, string(data)); err != nil {
		return exrcNoPerm, info, err
	}
	return exrcOK, info, nil
}

func exrcAllowed(path string, rootOwn, rootID bool) (exrcVerdict, os.FileInfo, error) {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return exrcNoExist, nil, nil
		}
		return exrcNoPerm, nil, err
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
