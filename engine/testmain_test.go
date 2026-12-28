package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestMain isolates the recovery directory for the whole engine test binary.
// Many tests (and benchmarks) edit buffers, and editing writes a recovery file;
// left to the default they would scatter recover.* files into the shared system
// recovery dir (/var/tmp/vi.recover, the recdir default) -- benchmarks that
// never quit, and tests that abort, leak them there. Point the default at a
// throwaway dir and remove it when the suite finishes. Tests that exercise
// recovery directly set their own recdir and are unaffected.
//
// The open-time look for recovery files (checkRecoveryOnOpen) is turned off
// for every engine the tests make, as govi -N does; the tests of the look
// turn it back on. And the tests must not leave recovery files behind: any
// left in the directory when the suite ends are listed and fail the run.
func TestMain(m *testing.M) {
	if dir := os.Getenv(fakeGoplsEnv); dir != "" {
		fakeGopls(dir) // this process is the gopls of a test
		return
	}
	defaultRecoveryCheck = false
	// Keep the path short: ":set all" display tests check that no option line
	// exceeds 80 columns, and a long recdir value would wrap the grid.
	dir, err := os.MkdirTemp("/tmp", "gvr.")
	if err != nil {
		if dir, err = os.MkdirTemp("", "gvr."); err != nil {
			panic(err)
		}
	}
	for i := range optDefs {
		if optDefs[i].name == "recdir" {
			optDefs[i].dS = dir
			break
		}
	}
	// The default follows the variable when an engine is made
	// (defaultOptions), so it must name the same directory.
	os.Setenv("GOTERM_ORACLE_PRESERVE", dir)
	code := m.Run()
	if left, _ := filepath.Glob(filepath.Join(dir, "recover.*")); len(left) > 0 {
		fmt.Fprintf(os.Stderr, "engine tests left %d recovery files in %s:\n", len(left), dir)
		for _, f := range left {
			hdr := "?"
			if rec, err := readRecoveryHeader(f); err == nil {
				hdr = rec.orig
			}
			fmt.Fprintf(os.Stderr, "  %s (File: %s)\n", filepath.Base(f), hdr)
		}
		if code == 0 {
			code = 1
		}
	}
	os.RemoveAll(dir)
	os.Exit(code)
}
