package main

import "testing"

// The host latches the engine's busy message for GoviBusyMessage, and drops
// it when the engine takes the message down.
func TestHostShowBusy(t *testing.T) {
	h := &host{}
	if h.busy.Load() != nil {
		t.Fatal("a new host has a busy message")
	}
	h.ShowBusy("Looking for recovery files; ^C to stop")
	if p := h.busy.Load(); p == nil || *p != "Looking for recovery files; ^C to stop" {
		t.Fatalf("busy = %v", p)
	}
	h.ShowBusy("")
	if h.busy.Load() != nil {
		t.Fatal("the busy message was not taken down")
	}
}
