package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// typeKeys feeds runes as typed keys.
func typeKeys(h int64, keys string) {
	hc := as(GoviTopLine(0), h)
	ci := GoviRows(0)
	for _, r := range keys {
		GoviKeyRune(hc, as(ci, int64(r)), 0)
	}
}

// Closing a tab asked only about the active screen: changes in another split
// screen went without a word. GoviUnsaved and the close-check walk cover
// every screen.
func TestCloseCheckOtherScreen(t *testing.T) {
	h := bridgeEditor(t)
	hc := as(GoviTopLine(0), h)
	first := goStr(GoviFilePath(hc))
	if filepath.Base(first) != "f.txt" {
		t.Fatalf("GoviFilePath = %q", first)
	}
	other := filepath.Join(filepath.Dir(first), "other.txt")
	if err := os.WriteFile(other, []byte("other\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	typeColon(h, "Edit "+other)
	pressEnter(h)
	if got := goStr(GoviFilePath(hc)); got != other {
		t.Fatalf("GoviFilePath in the new screen = %q, want %q", got, other)
	}
	typeKeys(h, "x\x17") // change other.txt, then ^W back to f.txt
	if got := goStr(GoviFilePath(hc)); got != first {
		t.Fatalf("GoviFilePath after ^W = %q, want %q", got, first)
	}
	if GoviModified(hc) != 0 {
		t.Fatal("the active screen is modified")
	}
	if GoviUnsaved(hc) != 1 {
		t.Fatal("GoviUnsaved misses the change in the other screen")
	}

	GoviCloseCheckBegin(hc)
	if GoviCloseCheckNext(hc) != 1 {
		t.Fatal("the walk found no file")
	}
	if got := goStr(GoviCloseCheckName(hc)); got != other {
		t.Fatalf("GoviCloseCheckName = %q, want %q", got, other)
	}
	if GoviCloseCheckKind(hc) != 0 {
		t.Fatalf("GoviCloseCheckKind = %d, want 0", GoviCloseCheckKind(hc))
	}
	if GoviCloseCheckSave(hc, nil) != 0 {
		t.Fatalf("GoviCloseCheckSave: %s", goStr(GoviSaveError(hc)))
	}
	if data, _ := os.ReadFile(other); string(data) != "ther\n" {
		t.Fatalf("other.txt = %q", data)
	}
	if GoviCloseCheckNext(hc) != 0 {
		t.Fatal("the walk gave the file twice")
	}
	if GoviUnsaved(hc) != 0 {
		t.Fatal("GoviUnsaved after the save")
	}
}

// GoviSave is :w: a read-only file is not written, and GoviSaveError says so.
func TestSaveReadonlyRefused(t *testing.T) {
	h := bridgeEditor(t)
	hc := as(GoviTopLine(0), h)
	path := goStr(GoviFilePath(hc))
	typeKeys(h, "x")
	typeColon(h, "set readonly")
	pressEnter(h)
	if GoviSave(hc, nil) != 1 {
		t.Fatal("GoviSave wrote a read-only file")
	}
	if got := goStr(GoviSaveError(hc)); !strings.HasPrefix(got, "Read-only file, not written") {
		t.Fatalf("GoviSaveError = %q", got)
	}
	if data, _ := os.ReadFile(path); string(data) != "hello world\nsecond line\n" {
		t.Fatalf("the file was written: %q", data)
	}
	typeColon(h, "set noreadonly")
	pressEnter(h)
	if GoviSave(hc, nil) != 0 {
		t.Fatalf("GoviSave: %s", goStr(GoviSaveError(hc)))
	}
	if got := goStr(GoviSaveError(hc)); got != "" {
		t.Fatalf("GoviSaveError after a good save = %q", got)
	}
}
