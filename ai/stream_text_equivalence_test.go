package ai

import (
	"io"
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf8"
)

// Reference implementation of the shared WHATWG UTF-8 text decoder, kept verbatim
// so the differential test can compare it against the production one for every split
// of the same bytes.

type referenceWebTextDecoder struct {
	pending []byte
	started bool
}

func (decoder *referenceWebTextDecoder) decode(data []byte, stream bool) string {
	data = append(decoder.pending, data...)
	decoder.pending = nil
	var text strings.Builder
	for len(data) > 0 {
		r, size := utf8.DecodeRune(data)
		if r == utf8.RuneError && size == 1 {
			if stream && !utf8.FullRune(data) {
				decoder.pending = append([]byte(nil), data...)
				break
			}
			text.WriteRune(utf8.RuneError)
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
		text.WriteRune(r)
	}
	return text.String()
}

// referenceAnthropicLines is the reader's line draining before the line buffer: the decoded text was concatenated onto a string and consumed from its start.

var webTextAlphabet = [][]byte{{'a'}, {'\r'}, {'\n'}, {'\r', '\n'}, {0xef, 0xbb, 0xbf}, {0xff}, {0xc3}, {0xc3, 0xa9}, {0xe4, 0xbd}, {0xe4, 0xbd, 0xa0}, {0xf0, 0x9f, 0x90}, {0xf0, 0x9f, 0x90, 0xb7}, {0xed, 0xa0, 0x80}, {0xf4, 0x90}, {0x80}}

func randomSplits(random *rand.Rand, data []byte, most int) [][]byte {
	var chunks [][]byte
	for len(data) > 0 {
		size := min(len(data), 1+random.IntN(most))
		chunks, data = append(chunks, data[:size]), data[size:]
	}
	return chunks
}

func TestWebTextDecoderMatchesReference(t *testing.T) {
	random := rand.New(rand.NewPCG(11, 12))
	for range 5000 {
		var data []byte
		for range random.IntN(16) {
			data = append(data, webTextAlphabet[random.IntN(len(webTextAlphabet))]...)
		}
		var got, want strings.Builder
		var appended []byte
		decoder, appender, reference := &webTextDecoder{}, &webTextDecoder{}, &referenceWebTextDecoder{}
		for _, chunk := range randomSplits(random, data, 6) {
			got.WriteString(decoder.decode(chunk, true))
			appended = appender.decodeTo(appended, chunk, true)
			want.WriteString(reference.decode(chunk, true))
		}
		got.WriteString(decoder.decode(nil, false))
		appended = appender.decodeTo(appended, nil, false)
		want.WriteString(reference.decode(nil, false))
		if got.String() != want.String() || string(appended) != want.String() {
			t.Fatalf("decoding % x: got %q (appending %q), want %q", data, got.String(), appended, want.String())
		}
	}
}

// splitChunkSource returns each chunk in a buffer it overwrites on the next read, then io.EOF.
type splitChunkSource struct {
	chunks [][]byte
	buffer []byte
}

func (source *splitChunkSource) ReadChunk() ([]byte, error) {
	for i := range source.buffer {
		source.buffer[i] = '#'
	}
	if len(source.chunks) == 0 {
		return nil, io.EOF
	}
	source.buffer = append(source.buffer[:0], source.chunks[0]...)
	source.chunks = source.chunks[1:]
	return source.buffer, nil
}
