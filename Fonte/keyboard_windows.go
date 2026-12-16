package main

// PC/AT set 1. An E0 prefix is represented by KEYEVENTF_EXTENDEDKEY.
// Key names are protocol identifiers, never raw codes supplied by the phone.
var scanCodes = map[string]uint16{
	"Esc": 1, "1": 2, "2": 3, "3": 4, "4": 5, "5": 6, "6": 7, "7": 8, "8": 9, "9": 10, "0": 11,
	"Minus": 12, "Equal": 13, "Backspace": 14, "Tab": 15,
	"Q": 16, "W": 17, "E": 18, "R": 19, "T": 20, "Y": 21, "U": 22, "I": 23, "O": 24, "P": 25,
	"Acute": 26, "BracketL": 27, "Enter": 28,
	"A": 30, "S": 31, "D": 32, "F": 33, "G": 34, "H": 35, "J": 36, "K": 37, "L": 38,
	"Cedilla": 39, "Tilde": 40, "Quote": 41, "BracketR": 43,
	"Z": 44, "X": 45, "C": 46, "V": 47, "B": 48, "N": 49, "M": 50,
	"Comma": 51, "Dot": 52, "Semicolon": 53, "NumMultiply": 55, "Space": 57, "CapsLock": 58,
	"F1": 59, "F2": 60, "F3": 61, "F4": 62, "F5": 63, "F6": 64, "F7": 65, "F8": 66, "F9": 67, "F10": 68,
	"ScrollLock": 70, "Num7": 71, "Num8": 72, "Num9": 73, "NumMinus": 74, "Num4": 75, "Num5": 76, "Num6": 77, "NumPlus": 78,
	"Num1": 79, "Num2": 80, "Num3": 81, "Num0": 82, "NumDecimal": 83, "Backslash": 86, "F11": 87, "F12": 88,
	"Slash": 0x73, "NumComma": 0x7e,
	"NumEnter": 0xe01c, "NumDivide": 0xe035, "Home": 0xe047, "Up": 0xe048, "PageUp": 0xe049,
	"Left": 0xe04b, "Right": 0xe04d, "End": 0xe04f, "Down": 0xe050, "PageDown": 0xe051,
	"Insert": 0xe052, "Del": 0xe053, "Menu": 0xe05d,
}
var modCodes = map[string]uint16{"Ctrl": 29, "Shift": 42, "Alt": 56, "Win": 0xe05b, "AltGr": 0xe038, "RCtrl": 0xe01d, "RShift": 54, "RWin": 0xe05c}

func scan(code uint16) winInput {
	flags := uint32(8)
	if code > 255 {
		flags |= 1
	}
	return key(0, code&255, flags)
}

var mediaKeys = map[string]uint16{"Mute": 0xad, "VolumeDown": 0xae, "VolumeUp": 0xaf, "Next": 0xb0, "Previous": 0xb1, "StopMedia": 0xb2, "PlayPause": 0xb3}

func chord(name string, mods []string) ([]winInput, error) {
	if len(mods) > 5 {
		return nil, invalid
	}
	var batch []winInput
	seen := map[string]bool{}
	for _, mod := range mods {
		code, ok := modCodes[mod]
		if !ok || seen[mod] {
			return nil, invalid
		}
		seen[mod] = true
		batch = append(batch, scan(code))
	}
	switch name {
	case "":
		if len(mods) == 0 {
			return nil, invalid
		}
	case "Pause":
		batch = append(batch, key(0x13, 0, 0))
	case "PrintScreen":
		batch = append(batch, key(0x2c, 0, 1))
	case "NumLock":
		batch = append(batch, key(0x90, 69, 1))
	default:
		if vk, ok := mediaKeys[name]; ok {
			batch = append(batch, key(vk, 0, 1))
			break
		}
		code, ok := scanCodes[name]
		if !ok {
			return nil, invalid
		}
		batch = append(batch, scan(code))
	}
	for i := len(batch) - 1; i >= 0; i-- {
		up := batch[i]
		up.Data[0] |= uint64(2) << 32
		batch = append(batch, up)
	}
	return batch, nil
}
