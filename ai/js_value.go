package ai

import (
	"bytes"
	"encoding/json"

	"github.com/Pi-in-Go/PiG/internal/jsstring"
)

// utf16Length is JavaScript's string.length: UTF-16 units, with a lone surrogate carried as WTF-8 counting as one unit.
func utf16Length(value string) int {
	return jsstring.Length(value)
}

// truncateUTF16 is value.slice(0, limit) in UTF-16 units. A cut inside a surrogate pair keeps the lone high surrogate as WTF-8, as every PiG string carries a JavaScript string's unpaired unit.
func truncateUTF16(value string, limit int) string {
	return jsstring.Slice(value, 0, limit)
}

func utf16Units(r rune) int {
	if r >= 0x10000 {
		return 2
	}
	return 1
}

// jsonKind reports the JSON type of raw the way JavaScript's typeof does: 'b'ool, 'n'umber, 'z' undefined, or the first
// byte for the object, array and string kinds. An empty raw is 0.
func jsonKind(raw json.RawMessage) byte {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return 0
	}
	switch trimmed[0] {
	case 't', 'f':
		return 'b'
	case 'n':
		return 'z'
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		return 'n'
	}
	return trimmed[0]
}
