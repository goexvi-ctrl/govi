package shell_test

import (
	"fmt"
	"strings"
	"testing"

	"govi/shell"
)

// Exercise the exported API the way an importing program would.
func TestPublicAPI(t *testing.T) {
	var out strings.Builder
	sh := shell.New()
	sh.SetOptions(shell.Options{Errexit: true})
	sh.SetArgs("demo", "alpha", "beta")
	sh.SetVar("GREETING", "hello")

	status := sh.Run(`echo "$GREETING $1 $2 ($#)"`, shell.NewIO(nil, &out, &out))
	if status != 0 {
		t.Fatalf("status = %d, want 0", status)
	}
	if got, want := out.String(), "hello alpha beta (2)\n"; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}

	sh.Run("COUNT=$((2 + 3))", shell.NewIO(nil, nil, nil))
	if v, ok := sh.Var("COUNT"); !ok || v != "5" {
		t.Errorf("COUNT = %q, %v; want \"5\", true", v, ok)
	}
	if !sh.Options().Errexit {
		t.Error("Options().Errexit = false, want true")
	}
}

func TestRegisterBuiltin(t *testing.T) {
	shell.RegisterBuiltin("greet", "say hello", func(s *shell.Shell, sio *shell.IO, args []string) int {
		fmt.Fprintf(sio.Out(), "hello, %s\n", strings.Join(args, " "))
		return 0
	})

	var out strings.Builder
	sh := shell.New()
	sh.Run("greet world | tr a-z A-Z", shell.NewIO(nil, &out, &out))
	if got, want := out.String(), "HELLO, WORLD\n"; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}
