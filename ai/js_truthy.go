package ai

import (
	"bytes"
	"encoding/json"
	"math"

	"github.com/Pi-in-Go/PiG/internal/jsnumber"
)

// jsTruthyJSON is the JavaScript truthiness of the value JSON.parse produces for raw; a missing member (nil raw) is undefined.
func jsTruthyJSON(raw json.RawMessage) bool {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return false
	}
	switch raw[0] {
	case 'n', 'f':
		return false
	case 't', '{', '[':
		return true
	case '"':
		return len(raw) > 2
	}
	value := jsnumber.FromJSON(raw)
	return value != 0 && !math.IsNaN(value)
}
