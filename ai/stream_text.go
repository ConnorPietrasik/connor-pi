package ai

// Streaming text helpers the OpenAI, SSE and pi-messages paths share: the WHATWG
// UTF-8 decoder, the body reader, the JSON scanning primitives and the JSON
// repair entry point.

import (
	"bytes"
	"encoding/json"
	"io"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/Pi-in-Go/PiG/internal/jsonparse"
	"github.com/Pi-in-Go/PiG/internal/jsonwire"
)

// incompleteUTF8Tail is the length of the sequence at the end of data that is well-formed so far but incomplete.
func incompleteUTF8Tail(data []byte) int {
	for i := len(data) - 1; i >= 0 && i >= len(data)-utf8.UTFMax+1; i-- {
		if data[i]&0xc0 != 0x80 {
			if utf8.FullRune(data[i:]) {
				return 0
			}
			return len(data) - i
		}
	}
	return 0
}

// anthropicParseJSON is parseJsonWithRepair (packages/ai/src/utils/json-parse.ts:85-95): it returns the text that parses, repaired when the original does not, or V8's JSON.parse message for the text that was last tried. valid reports that encoding/json also accepts the returned text (json.Valid); JSON.parse accepts text it rejects, such as nesting deeper than its limit.
func anthropicParseJSON(data string) (text string, valid bool, err error) {
	if jsonwire.Valid(data) {
		return data, true, nil
	}
	err = jsonparse.Validate([]byte(data))
	if err == nil {
		return data, false, nil
	}
	repaired := repairJSON(data)
	if repaired == data {
		return "", false, err
	}
	if jsonwire.Valid(repaired) {
		return repaired, true, nil
	}
	if err := jsonparse.Validate([]byte(repaired)); err != nil {
		return "", false, err
	}
	return repaired, false, nil
}

func readWebText(body io.Reader) ([]byte, error) {
	data, err := io.ReadAll(body)
	return webTextBytes(data), err
}

func webTextBytes(body []byte) []byte {
	if utf8.Valid(body) && !bytes.HasPrefix(body, utf8BOM) {
		return body
	}
	return []byte(fetchBodyText(body))
}

func anthropicSkipSpace(data string, i int) int {
	for i < len(data) && (data[i] == ' ' || data[i] == '\t' || data[i] == '\n' || data[i] == '\r') {
		i++
	}
	return i
}

func anthropicStringEnd(data string, start int) (int, bool) {
	escaped := false
	for i := start + 1; i < len(data); i++ {
		switch data[i] {
		case '\\':
			escaped = true
			i++
		case '"':
			return i + 1, escaped
		}
	}
	return len(data), escaped
}

func anthropicValueEnd(data string, start int) int {
	depth := 0
	for i := start; i < len(data); i++ {
		switch c := data[i]; c {
		case '"':
			i, _ = anthropicStringEnd(data, i)
			if depth == 0 {
				return i
			}
			i--
		case '{', '[':
			depth++
		case '}', ']':
			if depth == 0 {
				return i
			}
			depth--
			if depth == 0 {
				return i + 1
			}
		case ',', ' ', '\t', '\n', '\r':
			if depth == 0 {
				return i
			}
		}
	}
	return len(data)
}

type webTextDecoder struct {
	pending []byte
	started bool
}

func (decoder *webTextDecoder) decode(data []byte, stream bool) string {
	if text, ok := decoder.decodeValid(data, stream); ok {
		return string(text)
	}
	return string(decoder.decodeAppend(nil, data, stream))
}

func (decoder *webTextDecoder) decodeTo(dst, data []byte, stream bool) []byte {
	if text, ok := decoder.decodeValid(data, stream); ok {
		return append(dst, text...)
	}
	return decoder.decodeAppend(dst, data, stream)
}

func (decoder *webTextDecoder) decodeValid(data []byte, stream bool) (text []byte, ok bool) {
	if len(decoder.pending) > 0 {
		return nil, false
	}
	cut := len(data)
	if stream {
		cut -= incompleteUTF8Tail(data)
	}
	if !utf8.Valid(data[:cut]) {
		return nil, false
	}
	text = data[:cut]
	if cut < len(data) {
		decoder.pending = append([]byte(nil), data[cut:]...)
	}
	if cut > 0 && !decoder.started {
		decoder.started = true
		text = bytes.TrimPrefix(text, utf8BOM)
	}
	return text, true
}

func (decoder *webTextDecoder) decodeAppend(text, data []byte, stream bool) []byte {
	data = append(decoder.pending, data...)
	decoder.pending = nil
	for len(data) > 0 {
		r, size := utf8.DecodeRune(data)
		if r == utf8.RuneError && size == 1 {
			if stream && !utf8.FullRune(data) {
				decoder.pending = append([]byte(nil), data...)
				break
			}
			// A maximal subpart of an ill-formed sequence becomes one replacement character.
			text = utf8.AppendRune(text, utf8.RuneError)
			data = data[openAIInvalidUTF8Prefix(data):]
			decoder.started = true
			continue
		}
		wasStarted := decoder.started
		decoder.started = true
		data = data[size:]
		if !wasStarted && r == '\uFEFF' {
			continue
		}
		text = utf8.AppendRune(text, r)
	}
	return text
}

// numberOrFalsy and anthropicRecord are shared the same way: openai_responses_jsread.go
// and openai_chunk_jsread.go read a record's members through them.

func numberOrFalsy(object map[string]any, key string) bool {
	value, present := object[key]
	if !present || value == nil {
		return true
	}
	if _, isNumber := value.(json.Number); isNumber {
		return true
	}
	if jsTruthy(value) {
		return false
	}
	delete(object, key)
	return true
}

func anthropicRecord(text string) map[string]any {
	decoder := json.NewDecoder(bytes.NewReader([]byte(text)))
	decoder.UseNumber()
	var record map[string]any
	if decoder.Decode(&record) != nil {
		return nil
	}
	return record
}

func normalizeToolCallIdentifier(id string) string {
	var normalized [64]byte
	length := 0
	for _, r := range id {
		if length == len(normalized) {
			break
		}
		value := byte('_')
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
			value = byte(r)
		}
		normalized[length] = value
		length++
		if utf16.RuneLen(r) == 2 && length < len(normalized) {
			normalized[length] = '_'
			length++
		}
	}
	return string(normalized[:length])
}
