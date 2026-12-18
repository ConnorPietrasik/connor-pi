//go:build !pig_strip_mistral_conversations

package ai

import (
	"encoding/json"
	"slices"
	"strings"
)

func payloadHasZeroTemperature(payload any) bool {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return false
	}
	var decoded any
	if json.Unmarshal(encoded, &decoded) != nil {
		return false
	}
	var visit func(any) bool
	visit = func(value any) bool {
		switch value := value.(type) {
		case map[string]any:
			for key, child := range value {
				if strings.EqualFold(key, "temperature") {
					number, ok := child.(float64)
					return ok && number == 0
				}
				if visit(child) {
					return true
				}
			}
		case []any:
			if slices.ContainsFunc(value, visit) {
				return true
			}
		}
		return false
	}
	return visit(decoded)
}
