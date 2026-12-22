package codingagent

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"

	"github.com/Pi-in-Go/PiG/internal/jsonopts"
)

// orderedObjectValues returns the values of a JSON object in document order.
func orderedObjectValues(data json.RawMessage) ([]json.RawMessage, map[string]json.RawMessage, error) {
	decoder := jsontext.NewDecoder(bytes.NewReader(data), jsonopts.Parse)
	if _, err := decoder.ReadToken(); err != nil {
		return nil, nil, err
	}
	var values []json.RawMessage
	byKey := map[string]json.RawMessage{}
	for decoder.PeekKind() != '}' {
		key, err := jsonopts.ReadName(decoder) // the JavaScript key, not Token.String(): see jsonopts.ReadName
		if err != nil {
			return nil, nil, err
		}
		valueBytes, err := decoder.ReadValue()
		if err != nil {
			return nil, nil, err
		}
		value := json.RawMessage(bytes.Clone(valueBytes))
		values = append(values, value)
		byKey[key] = value
	}
	return values, byKey, nil
}