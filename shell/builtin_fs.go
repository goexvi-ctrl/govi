package shell

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func init() {
	reg("cd", "change the working directory", biCd)
	reg("pwd", "print the working directory", biPwd)
	reg("ls", "list directory contents", biLs)
	reg("cat", "concatenate files", biCat)
	reg("cp", "copy files", biCp)
	reg("mv", "move (rename) files", biMv)
	reg("rm", "remove files", biRm)
	reg("mkdir", "create directories", biMkdir)
	reg("rmdir", "remove empty directories", biRmdir)
	reg("touch", "create files / update timestamps", biTouch)
	reg("ln", "create links", biLn)
	reg("chmod", "change file modes (octal)", biChmod)
}

func readFileString(path string) (string, error) {
	b, err := os.ReadFile(path)
	return string(b), err
}

func biCd(s *Shell, sio *IO, args []string) int {
	type cdOpts struct {
		Physical bool `getopt:"-P resolve symlinks (default behavior)"`
		Logical  bool `getopt:"-L do not resolve symlinks (ignored)"`
	}
	rest, ok := parseFlags("cd", &cdOpts{}, args, sio)
	if !ok {
		return 2
	}
	var dir string
	printIt := false
	switch {
	case len(rest) == 0:
		dir, _ = s.getVar("HOME")
		if dir == "" {
			return errf(sio, "cd", "HOME not set")
		}
	case rest[0] == "-":
		dir, _ = s.getVar("OLDPWD")
		if dir == "" {
			return errf(sio, "cd", "OLDPWD not set")
		}
		printIt = true
	default:
		dir = rest[0]
	}
	old, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		return errf(sio, "cd", "%s: %v", dir, pathErr(err))
	}
	now, _ := os.Getwd()
	s.setVar("OLDPWD", old)
	s.setVar("PWD", now)
	if printIt {
		fmt.Fprintln(sio.out, now)
	}
	return 0
}

func pathErr(err error) string {
	if pe, ok := err.(*os.PathError); ok {
		return pe.Err.Error()
	}
	if le, ok := err.(*os.LinkError); ok {
		return le.Err.Error()
	}
	return err.Error()
}

func biPwd(s *Shell, sio *IO, args []string) int {
	wd, err := os.Getwd()
	if err != nil {
		return errf(sio, "pwd", "%v", err)
	}
	fmt.Fprintln(sio.out, wd)
	return 0
}

func biLs(s *Shell, sio *IO, args []string) int {
	type lsOpts struct {
		All  bool `getopt:"-a include entries whose names begin with a dot"`
		Long bool `getopt:"-l use a long listing format"`
		Dir  bool `getopt:"-d list directories themselves, not their contents"`
	}
	opts := &lsOpts{}
	rest, ok := parseFlags("ls", opts, args, sio)
	if !ok {
		return 2
	}
	if len(rest) == 0 {
		rest = []string{"."}
	}
	status := 0
	printEntry := func(path, name string) {
		if !opts.Long {
			fmt.Fprintln(sio.out, name)
			return
		}
		fi, err := os.Lstat(path)
		if err != nil {
			status = errf(sio, "ls", "%s: %v", path, pathErr(err))
			return
		}
		fmt.Fprintf(sio.out, "%s %8d %s %s\n",
			fi.Mode(), fi.Size(), fi.ModTime().Format("Jan _2 15:04"), name)
	}
	multi := len(rest) > 1
	for ai, p := range rest {
		fi, err := os.Stat(p)
		if err != nil {
			status = errf(sio, "ls", "%s: %v", p, pathErr(err))
			continue
		}
		if !fi.IsDir() || opts.Dir {
			printEntry(p, p)
			continue
		}
		ents, err := os.ReadDir(p)
		if err != nil {
			status = errf(sio, "ls", "%s: %v", p, pathErr(err))
			continue
		}
		if multi {
			if ai > 0 {
				fmt.Fprintln(sio.out)
			}
			fmt.Fprintf(sio.out, "%s:\n", p)
		}
		names := make([]string, 0, len(ents))
		for _, e := range ents {
			if !opts.All && strings.HasPrefix(e.Name(), ".") {
				continue
			}
			names = append(names, e.Name())
		}
		sort.Strings(names)
		for _, n := range names {
			printEntry(filepath.Join(p, n), n)
		}
	}
	return status
}

func biCat(s *Shell, sio *IO, args []string) int {
	type catOpts struct {
		Number bool `getopt:"-n number output lines"`
	}
	opts := &catOpts{}
	rest, ok := parseFlags("cat", opts, args, sio)
	if !ok {
		return 2
	}
	status := 0
	lineNo := 1
	emit := func(r io.Reader) {
		if !opts.Number {
			io.Copy(sio.out, r)
			return
		}
		for {
			line, err := readLine(r)
			if line == "" && err != nil {
				break
			}
			if _, werr := fmt.Fprintf(sio.out, "%6d\t%s\n", lineNo, line); werr != nil {
				break
			}
			lineNo++
			if err != nil {
				break
			}
		}
	}
	if len(rest) == 0 {
		emit(sio.in)
		return 0
	}
	for _, p := range rest {
		if p == "-" {
			emit(sio.in)
			continue
		}
		f, err := os.Open(p)
		if err != nil {
			status = errf(sio, "cat", "%s: %v", p, pathErr(err))
			continue
		}
		emit(f)
		f.Close()
	}
	return status
}

func biCp(s *Shell, sio *IO, args []string) int {
	type cpOpts struct {
		Recursive bool `getopt:"-r copy directories recursively"`
		RecAlias  bool `getopt:"-R copy directories recursively"`
		Force     bool `getopt:"-f overwrite without complaint"`
	}
	opts := &cpOpts{}
	rest, ok := parseFlags("cp", opts, args, sio)
	if !ok {
		return 2
	}
	recursive := opts.Recursive || opts.RecAlias
	if len(rest) < 2 {
		return errf(sio, "cp", "usage: cp [-rf] source... dest")
	}
	dest := rest[len(rest)-1]
	srcs := rest[:len(rest)-1]
	destInfo, derr := os.Stat(dest)
	destIsDir := derr == nil && destInfo.IsDir()
	if len(srcs) > 1 && !destIsDir {
		return errf(sio, "cp", "%s: not a directory", dest)
	}
	status := 0
	for _, src := range srcs {
		target := dest
		if destIsDir {
			target = filepath.Join(dest, filepath.Base(src))
		}
		if err := copyPath(src, target, recursive); err != nil {
			status = errf(sio, "cp", "%v", err)
		}
	}
	return status
}

func copyPath(src, dst string, recursive bool) error {
	fi, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("%s: %s", src, pathErr(err))
	}
	if fi.IsDir() {
		if !recursive {
			return fmt.Errorf("%s: is a directory (use -r)", src)
		}
		if err := os.MkdirAll(dst, fi.Mode().Perm()); err != nil {
			return err
		}
		ents, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, e := range ents {
			if err := copyPath(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name()), true); err != nil {
				return err
			}
		}
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("%s: %s", src, pathErr(err))
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, fi.Mode().Perm())
	if err != nil {
		return fmt.Errorf("%s: %s", dst, pathErr(err))
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func biMv(s *Shell, sio *IO, args []string) int {
	type mvOpts struct {
		Force bool `getopt:"-f overwrite without complaint"`
	}
	opts := &mvOpts{}
	rest, ok := parseFlags("mv", opts, args, sio)
	if !ok {
		return 2
	}
	if len(rest) < 2 {
		return errf(sio, "mv", "usage: mv [-f] source... dest")
	}
	dest := rest[len(rest)-1]
	srcs := rest[:len(rest)-1]
	destInfo, derr := os.Stat(dest)
	destIsDir := derr == nil && destInfo.IsDir()
	if len(srcs) > 1 && !destIsDir {
		return errf(sio, "mv", "%s: not a directory", dest)
	}
	status := 0
	for _, src := range srcs {
		target := dest
		if destIsDir {
			target = filepath.Join(dest, filepath.Base(src))
		}
		if err := os.Rename(src, target); err != nil {
			status = errf(sio, "mv", "%s: %v", src, pathErr(err))
		}
	}
	return status
}

func biRm(s *Shell, sio *IO, args []string) int {
	type rmOpts struct {
		Recursive bool `getopt:"-r remove directories recursively"`
		RecAlias  bool `getopt:"-R remove directories recursively"`
		Force     bool `getopt:"-f ignore missing files, never prompt"`
	}
	opts := &rmOpts{}
	rest, ok := parseFlags("rm", opts, args, sio)
	if !ok {
		return 2
	}
	recursive := opts.Recursive || opts.RecAlias
	if len(rest) == 0 && !opts.Force {
		return errf(sio, "rm", "missing operand")
	}
	status := 0
	for _, p := range rest {
		fi, err := os.Lstat(p)
		if err != nil {
			if !opts.Force {
				status = errf(sio, "rm", "%s: %v", p, pathErr(err))
			}
			continue
		}
		if fi.IsDir() {
			if !recursive {
				status = errf(sio, "rm", "%s: is a directory", p)
				continue
			}
			err = os.RemoveAll(p)
		} else {
			err = os.Remove(p)
		}
		if err != nil && !opts.Force {
			status = errf(sio, "rm", "%s: %v", p, pathErr(err))
		}
	}
	return status
}

func biMkdir(s *Shell, sio *IO, args []string) int {
	type mkdirOpts struct {
		Parents bool `getopt:"-p create parent directories as needed"`
	}
	opts := &mkdirOpts{}
	rest, ok := parseFlags("mkdir", opts, args, sio)
	if !ok {
		return 2
	}
	if len(rest) == 0 {
		return errf(sio, "mkdir", "missing operand")
	}
	status := 0
	for _, p := range rest {
		var err error
		if opts.Parents {
			err = os.MkdirAll(p, 0777)
		} else {
			err = os.Mkdir(p, 0777)
		}
		if err != nil {
			status = errf(sio, "mkdir", "%s: %v", p, pathErr(err))
		}
	}
	return status
}

func biRmdir(s *Shell, sio *IO, args []string) int {
	if len(args) == 0 {
		return errf(sio, "rmdir", "missing operand")
	}
	status := 0
	for _, p := range args {
		fi, err := os.Lstat(p)
		if err == nil && !fi.IsDir() {
			status = errf(sio, "rmdir", "%s: not a directory", p)
			continue
		}
		if err := os.Remove(p); err != nil {
			status = errf(sio, "rmdir", "%s: %v", p, pathErr(err))
		}
	}
	return status
}

func biTouch(s *Shell, sio *IO, args []string) int {
	type touchOpts struct {
		NoCreate bool `getopt:"-c do not create missing files"`
	}
	opts := &touchOpts{}
	rest, ok := parseFlags("touch", opts, args, sio)
	if !ok {
		return 2
	}
	if len(rest) == 0 {
		return errf(sio, "touch", "missing operand")
	}
	status := 0
	for _, p := range rest {
		if _, err := os.Stat(p); err != nil {
			if opts.NoCreate {
				continue
			}
			f, cerr := os.OpenFile(p, os.O_WRONLY|os.O_CREATE, 0666)
			if cerr != nil {
				status = errf(sio, "touch", "%s: %v", p, pathErr(cerr))
				continue
			}
			f.Close()
			continue
		}
		now := time.Now()
		if err := os.Chtimes(p, now, now); err != nil {
			status = errf(sio, "touch", "%s: %v", p, pathErr(err))
		}
	}
	return status
}

func biLn(s *Shell, sio *IO, args []string) int {
	type lnOpts struct {
		Symbolic bool `getopt:"-s create a symbolic link"`
		Force    bool `getopt:"-f remove existing destination"`
	}
	opts := &lnOpts{}
	rest, ok := parseFlags("ln", opts, args, sio)
	if !ok {
		return 2
	}
	if len(rest) != 2 {
		return errf(sio, "ln", "usage: ln [-sf] target linkname")
	}
	target, link := rest[0], rest[1]
	if fi, err := os.Stat(link); err == nil && fi.IsDir() {
		link = filepath.Join(link, filepath.Base(target))
	}
	if opts.Force {
		os.Remove(link)
	}
	var err error
	if opts.Symbolic {
		err = os.Symlink(target, link)
	} else {
		err = os.Link(target, link)
	}
	if err != nil {
		return errf(sio, "ln", "%v", pathErr(err))
	}
	return 0
}

func biChmod(s *Shell, sio *IO, args []string) int {
	if len(args) < 2 {
		return errf(sio, "chmod", "usage: chmod octal-mode file...")
	}
	mode, err := strconv.ParseUint(args[0], 8, 32)
	if err != nil {
		return errf(sio, "chmod", "%s: invalid octal mode", args[0])
	}
	status := 0
	for _, p := range args[1:] {
		if err := os.Chmod(p, os.FileMode(mode)); err != nil {
			status = errf(sio, "chmod", "%s: %v", p, pathErr(err))
		}
	}
	return status
}

func biUmask(s *Shell, sio *IO, args []string) int {
	if len(args) == 0 {
		old := syscall.Umask(0)
		syscall.Umask(old)
		fmt.Fprintf(sio.out, "%04o\n", old)
		return 0
	}
	n, err := strconv.ParseUint(args[0], 8, 32)
	if err != nil {
		return errf(sio, "umask", "%s: invalid octal mask", args[0])
	}
	syscall.Umask(int(n))
	return 0
}
