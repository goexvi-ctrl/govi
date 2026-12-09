package engine

import (
	"os"
	"testing"
)

// unsetEnv removes the variable for the rest of the test and restores it
// afterwards. An empty NEXINIT or EXINIT is not the same as none: as in nvi,
// a variable that is set counts even when it is empty (D399).
func unsetEnv(t *testing.T, name string) {
	t.Helper()
	t.Setenv(name, "") // records the old value for the cleanup
	os.Unsetenv(name)
}
