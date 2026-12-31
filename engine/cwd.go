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
		e.cwd = cleanPath(dir)
	}
}

// Cwd returns the working directory for relative file paths and :cd.
func (e *Engine) Cwd() string {
	return e.cwd
}

// InitCwd establishes the working directory from launch context, the process
// cwd, or $HOME when not already set.
func (e *Engine) InitCwd() { e.ensureCwd() }

// hostHome is the home directory a host has set, or "".
var hostHome string

// SetHomeDir gives all engines a home directory other than $HOME: "~", :cd
// without an argument and the startup files use it. The iPad app calls it before
// it makes the first engine, for there $HOME, the top of the app's container,
// cannot be written. $HOME itself stays as it is, for the frameworks of the
// system.
func SetHomeDir(dir string) { hostHome = dir }

func userHomeDir() (string, error) {
	if hostHome != "" {
		return hostHome, nil
	}
	return os.UserHomeDir()
}

// ensureCwd initializes cwd from the process working directory or $HOME.
func (e *Engine) ensureCwd() {
	if e.cwd != "" {
		return
	}
	if e.launchCtx.Cwd != "" {
		e.cwd = cleanPath(e.launchCtx.Cwd)
		return
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		e.cwd = wd
		return
	}
	if home, err := userHomeDir(); err == nil && home != "" {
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
	return JoinPath(e.cwd, path)
}

// JoinPath is the file that path names from the directory dir, path itself
// when it is absolute.
func JoinPath(dir, path string) string {
	if !filepath.IsAbs(path) {
		path = dir + "/" + path
	}
	return cleanPath(path)
}

// cleanPath is filepath.Clean, but it takes ".." as the system does: what is
// above a directory reached through a symbolic link is above the directory, not
// above the link, so taking "link/.." out of a path as text gives the name of
// another file (D531). When what comes before a ".." is not a directory the
// path is returned as it is, for the system call to fail on, as nvi's does.
func cleanPath(path string) string {
	if !strings.Contains(path, "..") {
		return filepath.Clean(path)
	}
	done := ""
	if filepath.IsAbs(path) {
		done = "/"
	}
	parts := strings.Split(path, "/")
	for _, p := range parts {
		if p != ".." {
			done = filepath.Join(done, p)
			continue
		}
		if done == "" || done == ".." || strings.HasSuffix(done, "/..") {
			done = filepath.Join(done, p)
			continue
		}
		info, err := os.Lstat(done)
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			if done, err = filepath.EvalSymlinks(done); err == nil {
				info, err = os.Stat(done)
			}
		}
		if err != nil || !info.IsDir() {
			return path
		}
		done = filepath.Join(done, "..")
	}
	return done
}

// canonicalPath resolves path against cwd and returns an absolute, cleaned path
// for buffer naming and :e / :w.
func (e *Engine) canonicalPath(path string) string {
	path = e.resolvePath(path)
	if path == "" {
		return path
	}
	if !filepath.IsAbs(path) {
		wd, err := os.Getwd()
		if err != nil {
			return path
		}
		return JoinPath(wd, path)
	}
	return cleanPath(path)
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
		home, err := userHomeDir()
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
		abs, err := e.cdTo(base + "/" + dir)
		if err == nil {
			e.cwd = abs
			e.infoMsg("New current directory: " + abs)
			return nil
		}
		cdErr = err
	}
	return fmt.Errorf("Error: %s: %s", dir, sysErrText(cdErr))
}

// cdTo resolves dir against the working directory and checks that it is a
// directory, returning chdir(2)'s error when it would fail. It returns the
// directory's own path, with no symbolic link in it, as getcwd(3) gives it after
// nvi's chdir (D531). The directory govi was started in keeps the name it had,
// which the shell takes from $PWD.
func (e *Engine) cdTo(dir string) (string, error) {
	target := JoinPath(e.cwd, dir)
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
	if start, err := os.Stat(processDir); err == nil && os.SameFile(start, info) {
		return processDir, nil
	}
	if real, err := filepath.EvalSymlinks(target); err == nil {
		target = real
	}
	return target, nil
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
