package tcell

import (
	"testing"

	tc "github.com/gdamore/tcell/v2"

	"govi/engine"
)

// TestTranslateCtrlUnderscore: tcell reports the ^_ byte (0x1f) as
// KeyCtrlUnderscore with no rune; it must reach the engine as Ctrl+'_' (the
// control code 0x1f), not as a NUL (D221).
func TestTranslateCtrlUnderscore(t *testing.T) {
	got := translateKey(tc.NewEventKey(tc.KeyCtrlUnderscore, 0, tc.ModCtrl))
	want := engine.KeyEvent{Rune: '_', Mods: engine.ModCtrl}
	if got != want {
		t.Fatalf("translateKey(^_) = %#v, want %#v", got, want)
	}
}
