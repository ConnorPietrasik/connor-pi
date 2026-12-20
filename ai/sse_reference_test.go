package ai

import "strings"

// referenceSSE mirrors Pi's shared SseDecoder (packages/ai/src/utils/sse.ts, Pi da7e26cc8):
// line endings LF, CRLF (including split across chunks), and lone CR; blank line flushes;
// data: strips at most one leading space and joins with "\n".
func referenceSSE(body []byte) []string {
	var dec sseTextDecoder
	text := dec.decode(body, false)
	var events []string
	var data []string
	hasEvent := false
	flush := func() {
		if !hasEvent && len(data) == 0 {
			return
		}
		if len(data) > 0 {
			events = append(events, strings.Join(data, "\n"))
		}
		hasEvent = false
		data = data[:0]
	}
	processLine := func(line string) {
		if line == "" {
			flush()
			return
		}
		if strings.HasPrefix(line, ":") {
			return
		}
		field, val, found := strings.Cut(line, ":")
		if !found {
			val = ""
		}
		val = strings.TrimPrefix(val, " ")
		switch field {
		case "event":
			hasEvent = val != ""
		case "data":
			data = append(data, val)
		}
	}
	start := 0
	for i := 0; i < len(text); i++ {
		if text[i] != '\r' && text[i] != '\n' {
			continue
		}
		processLine(text[start:i])
		if text[i] == '\r' && i+1 < len(text) && text[i+1] == '\n' {
			i++
		}
		start = i + 1
	}
	if start < len(text) {
		processLine(text[start:])
	}
	flush()
	return events
}
