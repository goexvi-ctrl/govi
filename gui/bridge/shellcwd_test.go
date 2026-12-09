package main

import (
	"strings"
	"testing"
)

func TestTerminalShellScriptCds(t *testing.T) {
	s := terminalDoScript("/bin/sh", "/usr/local/my dir")
	if !strings.Contains(s, `quoted form of "/usr/local/my dir"`) || !strings.Contains(s, `quoted form of "/bin/sh"`) {
		t.Fatalf("script %s", s)
	}
	if !strings.Contains(s, "cd ") || !strings.Contains(s, "exec ") {
		t.Fatalf("script %s", s)
	}
	quoted := terminalDoScript(`/Applications/My Shell`, `/tmp/a"b`)
	if !strings.Contains(quoted, `quoted form of "/tmp/a\"b"`) || !strings.Contains(quoted, `quoted form of "/Applications/My Shell"`) {
		t.Fatalf("quoted script %s", quoted)
	}
	plain := terminalDoScript("/bin/sh", "")
	if strings.Contains(plain, "cd ") || plain != `tell application "Terminal" to do script "/bin/sh -i"` {
		t.Fatalf("no cwd: %s", plain)
	}
}
