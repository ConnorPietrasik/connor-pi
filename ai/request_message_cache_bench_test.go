package ai

import (
	"fmt"
	"strings"
	"testing"
)

func oaiHistory(turns int) oaiRequest {
	request := oaiRequest{Model: "m", Stream: true, Messages: []oaiMessage{{Role: "system", Content: "system"}}}
	for i := range turns {
		id := fmt.Sprintf("call_%016d", i)
		request.Messages = append(request.Messages,
			oaiMessage{Role: "user", Content: fmt.Sprintf("hello %d", i)},
			oaiMessage{Role: "assistant", Content: "ok", ToolCalls: []oaiRequestToolCall{{ID: id, Type: "function", Function: &oaiRequestToolCallFunction{Name: "read", Arguments: fmt.Sprintf(`{"path":"/tmp/x","n":%d}`, i)}}}},
			oaiMessage{Role: "tool", ToolCallID: id, Content: strings.Repeat("result line\n", 10)})
	}
	return request
}

func benchmarkRequest(b *testing.B, request any, cached bool) {
	cache := newQuotedStringCache(1 << 30)
	if !cached {
		cache.messages = nil
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := marshalSpliced(request, cache, marshalRequestBody); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCompletionsRequest200Turns(b *testing.B) {
	b.Run("messages-cached", func(b *testing.B) { benchmarkRequest(b, oaiHistory(200), true) })
	b.Run("uncached", func(b *testing.B) { benchmarkRequest(b, oaiHistory(200), false) })
}
