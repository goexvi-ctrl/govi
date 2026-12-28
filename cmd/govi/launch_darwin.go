//go:build darwin

package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"govi/engine"
)

var (
	// Tests override osStat to control /dev/console and path existence checks.
	osStat = os.Stat
	// Tests override runCommand to stub launching GoVi.app via open(1).
	runCommand = func(cmd string, args ...string) error {
		return exec.Command(cmd, args...).Run()
	}
	makeWaitFifoFn = makeWaitFifo
	waitOnFifo     = waitForFifo
	// osCreateTemp is os.CreateTemp. Tests replace it to see whether a
	// failure path created a file.
	osCreateTemp = os.CreateTemp
)

// runGUI implements `govi -g`/`-G`: hand the files to GoVi.app through a
// govi:// URL.
//
// A GUI app launched by open(1) inherits neither the shell's cwd nor a file
// list, and URLs have length/encoding limits. So the launcher writes a one-shot
// payload file (cwd, the files to open, the silent flag, and the -G FIFO) into a
// fixed, app-owned directory, then runs `open "govi://open?ctx=<token>"` naming
// only that payload. GoVi.app validates the token, reads the payload from the
// fixed location, deletes it, and treats it as pure data -- it only opens files,
// never writing or executing anything from the payload. LaunchServices routes
// the govi:// URL to GoVi.app (cold or already running); no bundle lookup needed.
func runGUI(silent, wait bool, files []string) int {
	if wait && len(files) == 0 {
		fmt.Fprintln(os.Stderr, progName()+": -G requires at least one file")
		return 2
	}
	// GoVi.app runs as the user who owns the active graphical session and reads
	// its launch payload from that user's home dir. If we are a different user
	// (e.g. su'd to another account in a terminal), the app can never read what
	// we write, so refuse rather than silently open an empty window.
	if cuid, err := consoleUID(); err == nil {
		if me := os.Getuid(); uint32(me) != cuid {
			fmt.Fprintf(os.Stderr,
				"%s: -g must run as the user of the active graphical session (uid %d), but you are uid %d\n", progName(),
				cuid, me)
			return 1
		}
	}
	dir, err := launchPayloadDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, progName()+":", err)
		return 1
	}
	// Reject before creating a temp file or a FIFO. A line break in any
	// payload value becomes another key= line when GoVi.app reads it (D442).
	if err := rejectPayloadNewlines(files, "", ""); err != nil {
		fmt.Fprintln(os.Stderr, progName()+":", err)
		return 1
	}

	// Everything created below is ours until open succeeds. A later failure
	// (payload write, open) must not leave it for the next cold launch to
	// replay: the ctx- payload, the -G FIFO, and the vi.* temp made when
	// there were no file arguments.
	var fifo, tempFile, payload string
	cleanup := func() {
		if payload != "" {
			os.Remove(payload)
		}
		if fifo != "" {
			os.Remove(fifo)
		}
		if tempFile != "" {
			os.Remove(tempFile)
		}
	}
	fail := func(err error) int {
		cleanup()
		if err != nil {
			fmt.Fprintln(os.Stderr, progName()+":", err)
		}
		return 1
	}

	paths, err := resolveOpenPaths(files)
	if err != nil {
		return fail(err)
	}
	if len(paths) == 0 {
		return 1
	}
	if len(files) == 0 {
		tempFile = paths[0]
	}
	if wait {
		fifo, err = makeWaitFifoFn()
		if err != nil {
			return fail(err)
		}
	}

	token, err := writePayload(dir, silent, paths, fifo, "", -1, "")
	if err != nil {
		return fail(err)
	}
	payload = filepath.Join(dir, token)
	if err := runCommand("open", "govi://open?ctx="+token); err != nil {
		return fail(err)
	}
	// The app now owns the payload and, when there were no file arguments,
	// the temp file. Leave both. The FIFO stays until the wait finishes.
	payload = ""
	tempFile = ""
	if wait {
		waitOnFifo(fifo)
		os.Remove(fifo)
	}
	return 0
}

// consoleUID returns the uid of the user owning the active graphical session.
// On macOS the owner of /dev/console is the user logged in at the window server;
// with fast user switching only the *active* session owns it, so a backgrounded
// switched-out session is correctly not reported here. This is the uid GoVi.app
// will run as when launched via `open`.
func consoleUID() (uint32, error) {
	fi, err := osStat("/dev/console")
	if err != nil {
		return 0, err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, fmt.Errorf("cannot read /dev/console owner")
	}
	return st.Uid, nil
}

// launchPayloadDir is the fixed, app-owned directory GoVi.app validates payloads
// against, so a stray govi:// URL cannot point the app at an arbitrary file.
func launchPayloadDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "Library", "Application Support", "GoVi", "launch")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// resolveOpenPaths makes each file absolute and creates any that don't exist
// (like vi). With no files it creates a temp vi.XXXXXX -- an empty editor GoVi.app
// discards when its window/tab closes.
func resolveOpenPaths(files []string) ([]string, error) {
	if len(files) == 0 {
		f, err := osCreateTemp("", "vi.")
		if err != nil {
			return nil, err
		}
		name := f.Name()
		f.Close()
		return []string{name}, nil
	}
	cwd, _ := os.Getwd()
	var paths []string
	for _, f := range files {
		p := f
		if !filepath.IsAbs(p) {
			p = filepath.Join(cwd, p)
		}
		if _, err := osStat(p); err != nil {
			cf, err := os.OpenFile(p, os.O_CREATE, 0o644)
			if err != nil {
				fmt.Fprintf(os.Stderr, "%s: cannot create %s\n", progName(), p)
				continue
			}
			cf.Close()
		}
		paths = append(paths, p)
	}
	return paths, nil
}

// writePayload writes a one-shot launch payload (key=value lines; file= repeats)
// and returns its token, the base filename the govi:// URL references. state, when
// set, is the base name of a session file in the same directory: the app restores
// its buffer i into the tab it opens for the i'th file= line (see handoffToGUI),
// and focuses file active (-1: whichever tab opens last, as for -g). window is
// the argument of :gui, "" for none; an app too old to know it goes by its setting.
func writePayload(dir string, silent bool, paths []string, fifo, state string, active int, window string) (string, error) {
	// The on-disk format stays "key=value" lines, which is what an already
	// installed GoVi.app reads. A value that itself contains a line break
	// cannot be written that way: the app splits on every Swift newline.
	// Refuse it instead of encoding, so an older app still reads every
	// payload this launcher is willing to write.
	if err := rejectPayloadNewlines(paths, fifo, state); err != nil {
		return "", err
	}
	f, err := osCreateTemp(dir, "ctx-")
	if err != nil {
		return "", err
	}
	name := f.Name()
	ok := false
	defer func() {
		f.Close()
		if !ok {
			os.Remove(name)
		}
	}()
	var b strings.Builder
	if cwd, err := os.Getwd(); err == nil {
		fmt.Fprintf(&b, "cwd=%s\n", cwd)
	}
	if silent {
		b.WriteString("silent=1\n")
	}
	for _, p := range paths {
		fmt.Fprintf(&b, "file=%s\n", p)
	}
	if fifo != "" {
		fmt.Fprintf(&b, "fifo=%s\n", fifo)
	}
	if state != "" {
		fmt.Fprintf(&b, "state=%s\n", state)
	}
	if active >= 0 && active < len(paths) {
		fmt.Fprintf(&b, "active=%d\n", active)
	}
	if window != "" {
		fmt.Fprintf(&b, "window=%s\n", window)
	}
	if _, err := f.WriteString(b.String()); err != nil {
		return "", err
	}
	ok = true
	return filepath.Base(name), nil
}

// payloadNewline reports whether s contains a character Swift treats as a
// line break (Character.isNewline / Unicode.Scalar.Properties.isNewline):
// LF, VT, FF, CR, NEXT LINE, LINE SEPARATOR, PARAGRAPH SEPARATOR. GoVi.app
// splits the payload on every one of them.
func payloadNewline(s string) bool {
	for _, r := range s {
		switch r {
		case '\n', '\r', '\v', '\f', '\u0085', '\u2028', '\u2029':
			return true
		}
	}
	return false
}

// rejectPayloadNewlines refuses a launch whose working directory or any
// payload value would split into extra lines. fifo and state are checked
// too; the names this process invents do not contain line breaks, but a
// caller-supplied one might.
func rejectPayloadNewlines(paths []string, fifo, state string) error {
	if cwd, err := os.Getwd(); err == nil && payloadNewline(cwd) {
		return fmt.Errorf("working directory %q contains a line break", cwd)
	}
	for _, p := range paths {
		if payloadNewline(p) {
			return fmt.Errorf("file name %q contains a line break", p)
		}
	}
	if payloadNewline(fifo) {
		return fmt.Errorf("wait fifo %q contains a line break", fifo)
	}
	if payloadNewline(state) {
		return fmt.Errorf("session name %q contains a line break", state)
	}
	return nil
}

// makeWaitFifo creates a FIFO for -w; its path travels in the payload.
func makeWaitFifo() (string, error) {
	f, err := osCreateTemp("", "govwait.*")
	if err != nil {
		return "", err
	}
	path := f.Name()
	f.Close()
	os.Remove(path)
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// waitForFifo blocks until GoVi.app opens the write end and signals completion.
func waitForFifo(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = bufio.NewReader(f).ReadString('\n')
}

// guiHandoff is the engine's :gui hook on macOS (see engine.GUIHandoffFunc):
// the terminal session moves into GoVi.app, unwritten changes and all.
var guiHandoff engine.GUIHandoffFunc = handoffToGUI

// handoffToGUI takes the session file the engine wrote for :gui and asks
// GoVi.app to continue the session from it.
//
// It travels the same route as `govi -g`: the session file is moved into the
// fixed, app-owned launch directory and named in a one-shot payload, which a
// govi:// URL points the app at. The payload still lists the files, one per
// session buffer and in the same order, so the app opens its tabs exactly as it
// does for -g and then restores buffer i into the i'th tab. Nothing is written
// to the user's files: the unwritten changes travel inside the session file.
func handoffToGUI(sessionPath, window string) error {
	// GoVi.app runs as the user owning the active graphical session and reads
	// the payload from that user's home directory; handing off from another
	// account could never reach it (same check as runGUI).
	if cuid, err := consoleUID(); err == nil {
		if me := os.Getuid(); uint32(me) != cuid {
			return fmt.Errorf("the GUI runs as uid %d, this session as uid %d", cuid, me)
		}
	}
	sess, err := engine.ReadSession(sessionPath)
	if err != nil {
		return err
	}
	// Named buffer paths, and the working directory the payload records.
	// Checked before any temp file or session copy is created.
	names := make([]string, 0, len(sess.Buffers))
	for _, b := range sess.Buffers {
		if b.Path != "" {
			names = append(names, b.Path)
		}
	}
	if err := rejectPayloadNewlines(names, "", ""); err != nil {
		return err
	}
	dir, err := launchPayloadDir()
	if err != nil {
		return err
	}
	paths, created, err := sessionPaths(sess)
	if err != nil {
		return err
	}
	removeCreated := func() {
		for _, p := range created {
			os.Remove(p)
		}
	}
	state, err := moveIntoLaunchDir(sessionPath, dir)
	if err != nil {
		removeCreated()
		return err
	}
	statePath := filepath.Join(dir, state)
	token, err := writePayload(dir, false, paths, "", state, sess.Active, window)
	if err != nil {
		os.Remove(statePath)
		removeCreated()
		return err
	}
	if err := runCommand("open", "govi://open?ctx="+token); err != nil {
		os.Remove(statePath)
		os.Remove(filepath.Join(dir, token))
		removeCreated()
		return err
	}
	return nil
}

// sessionPaths lists the file each session buffer opens as, in buffer order. An
// unnamed buffer gets a fresh vi.XXXXXX temp file, the same throwaway `govi -g`
// with no file uses; its text arrives from the session, not from the temp. A
// buffer naming a file that does not exist yet (vi's "new file") keeps its path
// -- unlike `govi -g`, a handoff never creates files.
func sessionPaths(sess *engine.Session) (paths, created []string, err error) {
	paths = make([]string, 0, len(sess.Buffers))
	for _, b := range sess.Buffers {
		if b.Path != "" {
			paths = append(paths, b.Path)
			continue
		}
		var f *os.File
		f, err = osCreateTemp("", "vi.")
		if err != nil {
			for _, p := range created {
				os.Remove(p)
			}
			return nil, nil, err
		}
		name := f.Name()
		f.Close()
		created = append(created, name)
		paths = append(paths, name)
	}
	if len(paths) == 0 {
		return nil, nil, fmt.Errorf("no buffers to hand over")
	}
	return paths, created, nil
}

// moveIntoLaunchDir copies the session file into the app-owned launch directory
// under a one-shot "state-" name (the app only reads payload data from there)
// and removes the original. It copies rather than renames because the engine
// writes the session to $TMPDIR, which need not be on the same file system as
// the user's home directory.
func moveIntoLaunchDir(sessionPath, dir string) (string, error) {
	src, err := os.Open(sessionPath)
	if err != nil {
		return "", err
	}
	defer src.Close()
	dst, err := osCreateTemp(dir, "state-")
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		os.Remove(dst.Name())
		return "", err
	}
	if err := dst.Close(); err != nil {
		os.Remove(dst.Name())
		return "", err
	}
	os.Remove(sessionPath)
	return filepath.Base(dst.Name()), nil
}
