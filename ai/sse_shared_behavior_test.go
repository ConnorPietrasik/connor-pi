package ai

import (
	"reflect"
	"strings"
	"testing"
)

// Port of Pi main da7e26cc8bca83c15f04e83c9b468e79d8a35cfe (#12451):
// shared SSE parser behaviors.
func TestSSEFramesHandlesCRLFAndLoneCRAndMultiData(t *testing.T) {
	for _, tc := range []struct {
		name string
		sep  string
	}{
		{"LF", "\n"},
		{"CRLF", "\r\n"},
		{"CR", "\r"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := strings.Join([]string{
				": keepalive",
				`data: {"type":"response.output_text.delta",`,
				`data:  "delta":"hi"}`,
				"",
				`data: {"type":"response.completed"}`,
				"",
			}, tc.sep)
			for chunkSize := 1; chunkSize <= len(raw); chunkSize++ {
				var frames sseFrameDecoder
				var dec sseTextDecoder
				var events []string
				for i := 0; i < len(raw); i += chunkSize {
					end := min(i+chunkSize, len(raw))
					frames.add(&dec, []byte(raw[i:end]), false)
					for {
						ev, ok := frames.next()
						if !ok {
							break
						}
						events = append(events, ev)
					}
				}
				frames.add(&dec, nil, true)
				for {
					ev, ok := frames.next()
					if !ok {
						break
					}
					events = append(events, ev)
				}
				want := []string{
					"{\"type\":\"response.output_text.delta\",\n \"delta\":\"hi\"}",
					"{\"type\":\"response.completed\"}",
				}
				if !reflect.DeepEqual(events, want) {
					t.Fatalf("sep=%q chunkSize=%d events=%#v want=%#v", tc.sep, chunkSize, events, want)
				}
			}
		})
	}
}
