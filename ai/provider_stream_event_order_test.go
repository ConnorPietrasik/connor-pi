package ai

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// queuedTextDeltas lists the text deltas pushed to s and not yet consumed.
func queuedTextDeltas(s *AssistantMessageEventStream) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, event := range s.queue {
		if delta, ok := event.(TextDeltaEvent); ok {
			out = append(out, delta.Delta)
		}
	}
	return out
}

// longDelta is the first text delta. Its size keeps the parser busy normalizing it, so an observer that runs ahead of the parser sees it missing.
var longDelta = strings.Repeat("a", 1<<16)

// assertObserverFollowsNormalization streams two text deltas, longDelta then "b", without consuming the stream. Upstream awaits the observer for an event only
// when the adapter pulls that event, after it pushed everything the previous event produced (for example openai-responses-shared.ts:600-601,
// openai-responses-shared.ts:600-601), so the observer for "b" must find longDelta already pushed and the delta for "b" not yet pushed.
func assertObserverFollowsNormalization(t *testing.T, start func(OnProviderStreamEvent func(context.Context, any, *Model) error) (*AssistantMessageEventStream, error), isB func(map[string]any) bool) {
	t.Helper()
	for iteration := range 20 {
		streams := make(chan *AssistantMessageEventStream, 1)
		var atB []string
		observedB := false
		observe := func(_ context.Context, data any, _ *Model) error {
			event, _ := data.(map[string]any)
			if event == nil || !isB(event) {
				return nil
			}
			observedB = true
			select {
			case stream := <-streams:
				atB = queuedTextDeltas(stream)
				streams <- stream
			case <-time.After(10 * time.Second):
				return errors.New("stream was never returned")
			}
			return nil
		}
		stream, err := start(observe)
		if err != nil {
			t.Fatal(err)
		}
		streams <- stream
		result := stream.Result()
		if result.StopReason != StopReasonStop || !observedB {
			t.Fatalf("iteration %d: observed b=%v result=%#v", iteration, observedB, result)
		}
		if len(atB) != 1 || atB[0] != longDelta {
			t.Fatalf("iteration %d: observer for b ran with %d text deltas pushed, want only the first", iteration, len(atB))
		}
	}
}

func TestProviderStreamEventObserverFollowsNormalization(t *testing.T) {
	responsesWire := []string{
		`{"type":"response.created","response":{"id":"resp_order"}}`,
		`{"type":"response.output_item.added","output_index":0,"item":{"type":"message","id":"msg_1","role":"assistant","status":"in_progress","content":[]}}`,
		`{"type":"response.output_text.delta","output_index":0,"delta":"` + longDelta + `"}`,
		`{"type":"response.output_text.delta","output_index":0,"delta":"b"}`,
		`{"type":"response.output_item.done","output_index":0,"item":{"type":"message","id":"msg_1","role":"assistant","status":"completed","content":[{"type":"output_text","text":"` + longDelta + `b"}]}}`,
		`{"type":"response.completed","response":{"id":"resp_order","status":"completed","usage":{"input_tokens":5,"output_tokens":3,"total_tokens":8}}}`,
	}
	responsesB := func(event map[string]any) bool { return event["delta"] == "b" }

	t.Run("openai-responses, API key", func(t *testing.T) {
		provider, err := directAPIProvider(responsesTestModel("https://api.openai.com/v1", nil), "sk-test", nil)
		if err != nil {
			t.Fatal(err)
		}
		assertObserverFollowsNormalization(t, func(observe func(context.Context, any, *Model) error) (*AssistantMessageEventStream, error) {
			return provider.Stream(t.Context(), responsesUpstreamContext(), StreamOptions{OnProviderStreamEvent: observe, Fetch: sseResponse(sseFrames(responsesWire...))})
		}, responsesB)
	})
	t.Run("openai-completions, custom base URL without a default model", func(t *testing.T) {
		a := `{"id":"chatcmpl-order","model":"local-model","choices":[{"index":0,"delta":{"content":"` + longDelta + `"}}]}`
		b := `{"id":"chatcmpl-order","model":"local-model","choices":[{"index":0,"delta":{"content":"b"}}]}`
		stop := `{"id":"chatcmpl-order","model":"local-model","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`
		server := serveSSE(t, sseFrames(a, b, stop, "[DONE]"))
		model := &Model{ID: "local-model", Input: []string{"text"}, ProviderMeta: ProviderMetadata{API: APIOpenAICompletions, ProviderID: "local-compatible", BaseURL: server.URL}}
		assertObserverFollowsNormalization(t, func(observe func(context.Context, any, *Model) error) (*AssistantMessageEventStream, error) {
			return StreamSimple(t.Context(), model, helloTranscript(), StreamOptions{APIKey: "local-key", OnProviderStreamEvent: observe})
		}, func(event map[string]any) bool {
			choices, _ := event["choices"].([]any)
			if len(choices) == 0 {
				return false
			}
			delta, _ := choices[0].(map[string]any)["delta"].(map[string]any)
			return delta["content"] == "b"
		})
	})
}
