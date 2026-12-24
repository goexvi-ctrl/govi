package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// SetCwd sets this editor instance's working directory (per tab in GoVi.app).
func (e *Engine) SetCwd(dir string) {
	if dir != "" {
		e.cwd = filepath.Clean(dir)
	}
}

// Cwd returns the working directory for relative file paths and :cd.
func (e *Engine) Cwd() string {
	return e.cwd
}

// InitCwd establishes the working directory from launch context, the process
// cwd, or $HOME when not already set.
func (e *Engine) InitCwd() { e.ensureCwd() }

// ensureCwd initializes cwd from the process working directory or $HOME.
func (e *Engine) ensureCwd() {
	if e.cwd != "" {
		return
	}
	if e.launchCtx.Cwd != "" {
		e.cwd = filepath.Clean(e.launchCtx.Cwd)
		return
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		e.cwd = wd
		return
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		e.cwd = home
	}
}

// processDir is the directory the process was started in; it never changes.
var processDir, _ = os.Getwd()

// commandDir is the directory to start a shell command in. When the directory
// govi was started in has been removed, the command is left to inherit it, as
// nvi's are: it runs, and finds nothing there. When the directory of a :cd has,
// the command fails: govi never moved into it, and to run a command such as
// "rm *" in some other directory would be worse than not to run it (D578).
func (e *Engine) commandDir() string {
	e.ensureCwd()
	if e.cwd == processDir {
		if _, err := os.Stat(e.cwd); errors.Is(err, os.ErrNotExist) {
			return ""
		}
	}
	return e.cwd
}

// resolvePath maps a user-supplied path through this editor's cwd. Absolute
// paths and empty strings are returned unchanged.
func (e *Engine) resolvePath(path string) string {
	path = trimExBlanks(path)
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	e.ensureCwd()
	if e.cwd == "" {
		return path
	}
	return filepath.Clean(filepath.Join(e.cwd, path))
}

// canonicalPath resolves path against cwd and returns an absolute, cleaned path
// for buffer naming and :e / :w.
func (e *Engine) canonicalPath(path string) string {
	path = e.resolvePath(path)
	if path == "" {
		return path
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	return filepath.Clean(abs)
}

// exCd implements :cd[!] and :chdir[!] (ex/ex_cd.c).
func (e *Engine) exCd(c *exCmd) error {
	if e.scr.dirty() && !c.force {
		name := e.scr.name
		if name != "" && !filepath.IsAbs(name) {
			return fmt.Errorf("File modified since last complete write; write or use ! to override")
		}
	}

	// The syntax is "!f1o" (ex/ex_cmd.c): the argument is expanded like a
	// file name (% and #, shell metacharacters) and must come to at most one
	// name.
	dir := ""
	if arg := trimExBlanks(c.arg); arg != "" {
		names, err := e.expandFileArgs(arg)
		if err != nil {
			return err
		}
		if len(names) > 1 {
			return fmt.Errorf("Usage: %s", nviUsage[c.def.full])
		}
		if len(names) == 1 {
			dir = names[0]
		}
	}
	homeCd := dir == ""
	if homeCd {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return fmt.Errorf("Unable to find home directory location")
		}
		dir = home
	}

	e.ensureCwd()
	abs, cdErr := e.cdTo(dir)
	if cdErr == nil {
		e.cwd = abs
		return nil
	}

	// A failure is nvi's M_SYSERR for the directory, with the error of the
	// last chdir tried (ex_cd.c: "Error: dir: Not a directory").
	if homeCd || cdDirectOnly(dir) {
		return fmt.Errorf("Error: %s: %s", dir, sysErrText(cdErr))
	}

	cdpath := e.scr.opts.Str("cdpath")
	if cdpath == "" {
		if p := os.Getenv("CDPATH"); p != "" {
			cdpath = p
		} else {
			cdpath = ":"
		}
	}
	for _, prefix := range cdpathPrefixes(cdpath) {
		base := prefix
		if base == "." {
			base = e.cwd
		}
		candidate := filepath.Join(base, dir)
		abs, err := e.cdTo(candidate)
		if err == nil {
			e.cwd = abs
			e.scr.msg = fmt.Sprintf("New current directory: %s", abs)
			e.scr.msgKind = MsgInfo
			return nil
		}
		cdErr = err
	}
	return fmt.Errorf("Error: %s: %s", dir, sysErrText(cdErr))
}

// cdTo resolves dir against the working directory and checks that it is a
// directory, returning chdir(2)'s error when it would fail.
func (e *Engine) cdTo(dir string) (string, error) {
	target := dir
	if !filepath.IsAbs(target) {
		target = filepath.Join(e.cwd, target)
	}
	target = filepath.Clean(target)
	info, err := os.Stat(target)
	if err != nil {
		var pe *os.PathError
		if errors.As(err, &pe) {
			return "", pe.Err
		}
		return "", err
	}
	if !info.IsDir() {
		return "", syscall.ENOTDIR
	}
	return filepath.Abs(target)
}

// cdDirectOnly reports a directory that :cd tries only as given, not along
// cdpath: one beginning with "/", ".", or ".." followed by "/" or nothing
// (ex_cd.c).
func cdDirectOnly(dir string) bool {
	return strings.HasPrefix(dir, "/") || dir == "." || dir == ".." || strings.HasPrefix(dir, "../")
}

func cdpathPrefixes(cdpath string) []string {
	parts := strings.Split(cdpath, ":")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" || p == "." {
			out = append(out, ".")
		} else {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return []string{"."}
	}
	return out
}
