package engine

import "testing"

// D496: "No files named %s, readable by you, to recover" is an M_INFO
// message (nvi common/recover.c rcv_read). A script does not show it, and
// the command still fails. Interactive ex and a vi colon line still print
// the sentence, not as an error (D304, D321).

const noRecover2 = "No files named 2, readable by you, to recover"

func TestRecoverInfoSilentInScript(t *testing.T) {
	for _, cmd := range []string{"recover 2", "rec 2"} {
		e, _, _ := newRecEngine(t, "alpha\n")
		e.EnterEx()
		e.SetScriptLine(1)
		out, err := e.ExBatchLine(cmd)
		if len(out) != 0 || err == nil || err.Error() != "" {
			t.Fatalf("%s: out %q err %v, want a quiet failure", cmd, out, err)
		}
	}

	e, _, _ := newRecEngine(t, "alpha\n")
	e.EnterEx()
	e.SetScriptLine(1)
	out, err := e.ExBatchLine("recover 2|p")
	if len(out) != 0 || err == nil || err.Error() != pendingDiscardedMsg {
		t.Fatalf("recover 2|p: out %q err %v, want only %q", out, err, pendingDiscardedMsg)
	}
}

func TestRecoverInfoShownInQ(t *testing.T) {
	e, _, _ := newRecEngine(t, "alpha\n")
	e.EnterEx()
	lines := e.ExFeed("recover 2")
	if len(lines) != 1 || lines[0].Text != noRecover2 || lines[0].Inverse {
		t.Fatalf("Q: %+v, want the sentence, not inverse", lines)
	}
}

func TestRecoverInfoInVi(t *testing.T) {
	e, _, _ := newRecEngine(t, "alpha\n")
	err := e.exExecute("recover 2")
	if err == nil || err.Error() != noRecover2 {
		t.Fatalf("vi: %v, want %q", err, noRecover2)
	}
}
