package main

import (
	"errors"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

// INPUT on Windows x64: DWORD, padding, 32-byte union (MOUSEINPUT or KEYBDINPUT).
type winInput struct {
	Kind uint32
	Pad  uint32
	Data [4]uint64
}
type keyboardInput struct {
	VK, Scan uint16
	Flags    uint32
}
type mouseInput struct {
	X, Y        int32
	Data, Flags uint32
}

var sendInput = syscall.NewLazyDLL("user32.dll").NewProc("SendInput")
var errInput = errors.New("Windows recusou a entrada")

func mouse(flags uint32, x, y, data int) winInput {
	var v winInput
	*(*mouseInput)(unsafe.Pointer(&v.Data[0])) = mouseInput{int32(x), int32(y), uint32(data), flags}
	return v
}
func key(vk, scan uint16, flags uint32) winInput {
	v := winInput{Kind: 1}
	*(*keyboardInput)(unsafe.Pointer(&v.Data[0])) = keyboardInput{vk, scan, flags}
	return v
}

var keys = map[string]uint16{"Backspace": 8, "Tab": 9, "Enter": 13, "Esc": 27, "Left": 37, "Up": 38, "Right": 39, "Down": 40, "Del": 46, "F5": 116}
var combos = map[string]uint16{"Ctrl+C": 67, "Ctrl+V": 86, "Ctrl+Z": 90, "Ctrl+S": 83, "Ctrl+A": 65, "Ctrl+X": 88}

type event struct {
	T    string   `json:"t"`
	X    int      `json:"x,omitempty"`
	Y    int      `json:"y,omitempty"`
	V    string   `json:"v,omitempty"`
	Mods []string `json:"mods,omitempty"`
}

var invalid = errors.New("evento inválido")

func (e event) inputs() ([]winInput, error) {
	switch e.T {
	case "chord":
		return chord(e.V, e.Mods)
	case "move":
		if e.X < -600 || e.X > 600 || e.Y < -600 || e.Y > 600 {
			return nil, invalid
		}
		return []winInput{mouse(1, e.X, e.Y, 0)}, nil
	case "wheel":
		if e.Y < -6 || e.Y > 6 || e.Y == 0 {
			return nil, invalid
		}
		return []winInput{mouse(0x800, 0, 0, 120*e.Y)}, nil
	case "zoom":
		if e.Y < -3 || e.Y > 3 || e.Y == 0 {
			return nil, invalid
		}
		return []winInput{key(17, 0, 0), mouse(0x800, 0, 0, 120*e.Y), key(17, 0, 2)}, nil
	case "click":
		if e.V == "left" {
			return []winInput{mouse(2, 0, 0, 0), mouse(4, 0, 0, 0)}, nil
		}
		if e.V == "right" {
			return []winInput{mouse(8, 0, 0, 0), mouse(16, 0, 0, 0)}, nil
		}
	case "down":
		return []winInput{mouse(2, 0, 0, 0)}, nil
	case "up":
		return []winInput{mouse(4, 0, 0, 0)}, nil
	case "key":
		if vk, ok := keys[e.V]; ok {
			var flags uint32
			if vk >= 37 && vk <= 46 {
				flags = 1
			}
			return []winInput{key(vk, 0, flags), key(vk, 0, flags|2)}, nil
		}
		if vk, ok := combos[e.V]; ok {
			return []winInput{key(17, 0, 0), key(vk, 0, 0), key(vk, 0, 2), key(17, 0, 2)}, nil
		}
	case "text":
		if len(e.V) == 0 || len(e.V) > 1024 {
			return nil, invalid
		}
		var batch []winInput
		for _, unit := range utf16.Encode([]rune(e.V)) {
			if unit == 10 || unit == 9 {
				if unit == 10 {
					unit = 13
				}
				batch = append(batch, key(unit, 0, 0), key(unit, 0, 2))
			} else if unit < 32 || unit == 127 {
				return nil, invalid
			} else {
				batch = append(batch, key(0, unit, 4), key(0, unit, 6))
			}
		}
		return batch, nil
	}
	return nil, invalid
}
func inject(batch []winInput) error {
	if len(batch) == 0 || unsafe.Sizeof(uintptr(0)) != 8 {
		return errInput
	}
	n, _, _ := sendInput.Call(uintptr(len(batch)), uintptr(unsafe.Pointer(&batch[0])), unsafe.Sizeof(batch[0]))
	if n != uintptr(len(batch)) {
		if n > 0 && n < uintptr(len(batch)) {
			// Complete releases after a partial insertion, without repeating any presses.
			for i := int(n); i < len(batch); i++ {
				b := &batch[i]
				if b.Kind == 1 && (*keyboardInput)(unsafe.Pointer(&b.Data[0])).Flags&2 != 0 || b.Kind == 0 && (*mouseInput)(unsafe.Pointer(&b.Data[0])).Flags&20 != 0 {
					sendInput.Call(1, uintptr(unsafe.Pointer(b)), unsafe.Sizeof(*b))
				}
			}
		}
		return errInput
	}
	return nil
}
