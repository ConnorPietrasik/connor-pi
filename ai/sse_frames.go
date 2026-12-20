package ai

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

// sseFrameBufferReuse is the largest pending-line buffer kept once its line is consumed.
const sseFrameBufferReuse = 64 << 10

// sseFrameDecoder mirrors Pi's shared SseDecoder (packages/ai/src/utils/sse.ts, Pi da7e26cc8):
// lines end with LF, CRLF (including split across chunks), or lone CR; a blank line flushes
// the event; data lines strip at most one leading space after "data:" and join with "\n".
// Only newly appended bytes are scanned, so large events cost linear time.
type sseFrameDecoder struct {
	pendingLine   []byte
	skipLeadingLF bool
	hasEvent      bool
	data          []string
	events        []string
	eventHead     int
}

func (frames *sseFrameDecoder) processLine(line string) {
	if line == "" {
		frames.flush()
		return
	}
	if strings.HasPrefix(line, ":") {
		return
	}
	field, value, found := strings.Cut(line, ":")
	if !found {
		value = ""
	}
	value = strings.TrimPrefix(value, " ")
	switch field {
	case "event":
		frames.hasEvent = value != ""
	case "data":
		frames.data = append(frames.data, value)
	}
}

func (frames *sseFrameDecoder) flush() {
	if !frames.hasEvent && len(frames.data) == 0 {
		return
	}
	if len(frames.data) > 0 {
		frames.events = append(frames.events, strings.Join(frames.data, "\n"))
	}
	frames.hasEvent = false
	clear(frames.data)
	frames.data = frames.data[:0]
}

func (frames *sseFrameDecoder) feedText(chunk []byte, done bool) {
	if frames.eventHead > 0 && frames.eventHead == len(frames.events) {
		clear(frames.events)
		frames.events = frames.events[:0]
		frames.eventHead = 0
	}
	i := 0
	if frames.skipLeadingLF && len(chunk) > 0 {
		frames.skipLeadingLF = false
		if chunk[0] == '\n' {
			i = 1
		}
	}
	start := i
	for ; i < len(chunk); i++ {
		ch := chunk[i]
		if ch != '\r' && ch != '\n' {
			continue
		}
		var line string
		if len(frames.pendingLine) > 0 {
			frames.pendingLine = append(frames.pendingLine, chunk[start:i]...)
			line = string(frames.pendingLine)
			if cap(frames.pendingLine) > sseFrameBufferReuse {
				frames.pendingLine = nil
			} else {
				frames.pendingLine = frames.pendingLine[:0]
			}
		} else {
			line = string(chunk[start:i])
		}
		frames.processLine(line)
		if ch == '\r' {
			if i+1 < len(chunk) {
				if chunk[i+1] == '\n' {
					i++
				}
			} else {
				frames.skipLeadingLF = true
			}
		}
		start = i + 1
	}
	if start < len(chunk) {
		frames.pendingLine = append(frames.pendingLine, chunk[start:]...)
	}
	if done {
		frames.skipLeadingLF = false
		if len(frames.pendingLine) > 0 {
			line := string(frames.pendingLine)
			frames.pendingLine = frames.pendingLine[:0]
			frames.processLine(line)
		}
		frames.flush()
	}
}

// next takes the next completed event's data payload.
func (frames *sseFrameDecoder) next() (string, bool) {
	if frames.eventHead >= len(frames.events) {
		return "", false
	}
	ev := frames.events[frames.eventHead]
	frames.events[frames.eventHead] = ""
	frames.eventHead++
	if frames.eventHead == len(frames.events) {
		frames.events = frames.events[:0]
		frames.eventHead = 0
	}
	return ev, true
}

// sseTextDecoder decodes UTF-8 incrementally, holding an incomplete trailing sequence for the next call.
type sseTextDecoder struct {
	pending []byte
	started bool
}

func (decoder *sseTextDecoder) decode(data []byte, stream bool) string {
	data = append(decoder.pending, data...)
	decoder.pending = nil
	var text strings.Builder
	for len(data) > 0 {
		if !utf8.FullRune(data) {
			if stream {
				decoder.pending = append([]byte(nil), data...)
				break
			}
			text.WriteRune(utf8.RuneError)
			break
		}
		r, size := utf8.DecodeRune(data)
		if r == utf8.RuneError && size == 1 {
			size = openAIInvalidUTF8Prefix(data)
		}
		data = data[size:]
		if !decoder.started {
			decoder.started = true
			if r == '\ufeff' {
				continue
			}
		}
		text.WriteRune(r)
	}
	return text.String()
}

// decodeTo appends the decoded text of data to dst. Well-formed UTF-8 with no sequence pending is the text itself, without a leading byte order mark and with an incomplete trailing sequence of a streaming call kept for the next one; other data is decoded rune by rune.
func (decoder *sseTextDecoder) decodeTo(dst, data []byte, stream bool) []byte {
	if len(decoder.pending) == 0 {
		cut := len(data)
		if stream {
			cut -= incompleteUTF8Tail(data)
		}
		if utf8.Valid(data[:cut]) {
			text := data[:cut]
			if cut < len(data) {
				decoder.pending = append([]byte(nil), data[cut:]...)
			}
			if cut > 0 && !decoder.started {
				decoder.started = true
				text = bytes.TrimPrefix(text, utf8BOM)
			}
			return append(dst, text...)
		}
	}
	return append(dst, decoder.decode(data, stream)...)
}

// add appends the decoded text of one read and extracts every completed event's joined data payload.
func (frames *sseFrameDecoder) add(decoder *sseTextDecoder, data []byte, done bool) {
	decoded := decoder.decodeTo(nil, data, !done)
	frames.feedText(decoded, done)
}
