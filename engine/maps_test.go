package engine

import "testing"

func TestMapCommand(t *testing.T) {
	e, _, _ := newTestEngine(t, "alpha\nbeta\ngamma\n")
	e.exExecute("map X dd") // X deletes a line
	drive(e, "X")
	if got := bufText(e); got != "beta\ngamma" {
		t.Fatalf("map X dd: got %q", got)
	}
}

func TestMapMultiChar(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\n")
	e.exExecute("map ,d dd")
	drive(e, ",d")
	if got := bufText(e); got != "two" {
		t.Fatalf("map ,d dd: got %q", got)
	}
}

func TestMapPrefixAmbiguity(t *testing.T) {
	// "z" and "zz" both mapped: nvi's seq_find meets the shorter lhs first,
	// so "z" runs at once (D151): zj goes to line 2, then down to line 3.
	e, _, _ := newTestEngine(t, "a\nb\nc\n")
	e.exExecute("map zz G") // zz -> last line
	e.exExecute("map z 2G") // z -> line 2
	drive(e, "zj")
	if e.scr.cursor.Line != 3 {
		t.Fatalf("ambiguous map: line %d, want 3", e.scr.cursor.Line)
	}
	e, _, _ = newTestEngine(t, "a\nb\nc\nd\n")
	e.exExecute("map zz G")
	e.exExecute("map z 2G")
	drive(e, "z") // a full match: no wait for "zz"
	if e.scr.cursor.Line != 2 || e.MapPending() {
		t.Fatalf("z with zz mapped: line %d, pending %v; want line 2 at once", e.scr.cursor.Line, e.MapPending())
	}
}

func TestMapTimeout(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\nb\nc\nd\n")
	e.exExecute("map jj G")
	drive(e, "j") // a partial match: waits
	if e.scr.cursor.Line != 1 || !e.MapPending() {
		t.Fatalf("should still be waiting, line %d", e.scr.cursor.Line)
	}
	e.Input(TimeoutEvent{}) // the timeout runs j unmapped
	if e.scr.cursor.Line != 2 {
		t.Fatalf("after timeout: line %d, want 2", e.scr.cursor.Line)
	}
}

func TestMapInsert(t *testing.T) {
	e, _, _ := newTestEngine(t, "\n")
	e.exExecute("map! jk \x1b") // jk -> ESC in insert mode (literal escape)
	drive(e, "ihello")
	drive(e, "jk") // exit insert via the map
	drive(e, "x")  // now in command mode, delete a char
	if got := bufText(e); got != "hell" {
		t.Fatalf("insert map jk->ESC: got %q", got)
	}
}

func TestUnmap(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\nb\n")
	e.exExecute("map X dd")
	e.exExecute("unmap X")
	drive(e, "X") // no longer mapped; 'X' is delete-char-before (no-op at col 0)
	if got := bufText(e); got != "a\nb" {
		t.Fatalf("after unmap: got %q", got)
	}
}

func TestAbbreviate(t *testing.T) {
	e, _, _ := newTestEngine(t, "\n")
	e.exExecute("ab teh the")
	drive(e, "iteh \x1b") // typing space after 'teh' expands it
	if got := bufText(e); got != "the " {
		t.Fatalf("abbrev: got %q", got)
	}
}

func TestAbbreviateOnEsc(t *testing.T) {
	e, _, _ := newTestEngine(t, "\n")
	e.exExecute("ab fn function")
	drive(e, "ifn\x1b")
	if got := bufText(e); got != "function" {
		t.Fatalf("abbrev on esc: got %q", got)
	}
}
