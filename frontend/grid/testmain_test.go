package grid

import (
	"os"
	"testing"
)

// TestMain gives the grid tests a recovery directory they can write. The
// open of a file checks it (nvi rcv_tmp), and the default /var/tmp/vi.recover
// may belong to another user.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("/tmp", "ggrid.")
	if err != nil {
		panic(err)
	}
	os.Setenv("GOTERM_ORACLE_PRESERVE", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
