package main

import (
	"testing"

	"govi/engine"
)

// GoviTakeBell tells a flash (the flash option, on by default) from a beep.
func TestTakeBell(t *testing.T) {
	in := bufTab(t)
	nextHandle++
	insts[nextHandle] = in
	t.Cleanup(func() { delete(insts, nextHandle) })
	hc := as(GoviTopLine(0), nextHandle)
	for _, c := range []struct {
		cmd  string
		want int
	}{{"set flash?", 2}, {"set noflash", 1}, {"set flash", 2}} {
		if err := in.eng.RunEx(c.cmd); err != nil {
			t.Fatal(err)
		}
		in.eng.Input(engine.KeyEvent{Rune: 'h'})
		if got := int(GoviTakeBell(hc)); got != c.want {
			t.Errorf(":%s: %d, want %d", c.cmd, got, c.want)
		}
		if got := int(GoviTakeBell(hc)); got != 0 {
			t.Errorf(":%s: %d the second time", c.cmd, got)
		}
	}
}
