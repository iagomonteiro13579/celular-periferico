package main

import "testing"

func TestKeyboard(t *testing.T) {
	for id := range scanCodes {
		b, err := chord(id, []string{"Ctrl", "Shift"})
		if err != nil || len(b) != 6 || b[0] != key(0, 29, 8) || b[4] != key(0, 42, 10) || b[5] != key(0, 29, 10) {
			t.Fatal(id)
		}
	}
	b, _ := chord("Left", []string{"Win"})
	if b[0] != key(0, 91, 9) || b[1] != key(0, 75, 9) || b[2] != key(0, 75, 11) || b[3] != key(0, 91, 11) {
		t.Fatal("extended")
	}
	b, _ = chord("P", []string{"Ctrl", "Shift"})
	if b[2] != key(0, 25, 8) || b[3] != key(0, 25, 10) {
		t.Fatal("Ctrl Shift P")
	}
	for _, name := range []string{"NumLock", "Pause", "PrintScreen", "F12", "Esc", "Cedilla", "Num7", "NumEnter"} {
		if b, err := chord(name, nil); err != nil || len(b) != 2 {
			t.Fatal(name)
		}
	}
	if _, err := chord("A", []string{"Ctrl", "Ctrl"}); err == nil {
		t.Fatal("duplicate")
	}
	if _, err := chord("x", nil); err == nil {
		t.Fatal("unknown")
	}
	if _, err := chord("A", []string{"Other"}); err == nil {
		t.Fatal("unknown mod")
	}
	if _, err := chord("", nil); err == nil {
		t.Fatal("empty")
	}
}
