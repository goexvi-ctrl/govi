package main

import (
	"fmt"
	"os"
	"testing"
)

// TestMain gives the tests that run the editor in this process a throwaway
// recovery directory (the default recdir honors GOTERM_ORACLE_PRESERVE), so
// they never write to, or report on, the shared /var/tmp/vi.recover. Tests
// that start govi as a child pass the variable on, or set their own.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "govi-cmd-rec.")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	os.Setenv("GOTERM_ORACLE_PRESERVE", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
