package codingagent

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

// The tool choice object an extension sends reaches the wire with its members in the order the extension wrote them: the bridge hands the
// caller's object on untouched. It was asserted on the Anthropic wire (anthropic-messages.ts:1587-1593), which this fork does not build;
// the invariant is about member order, so it is asserted on the completions wire instead.
// as the JSON text it received.
func TestSubprocessToolChoiceObjectReachesTheWireInTheOrderSent(t *testing.T) {
	var tools []ai.ToolSchema
	if err := json.Unmarshal([]byte(`[{"name":"read","description":"Read a file","parameters":{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}}]`), &tools); err != nil {
		t.Fatal(err)
	}
	for _, sent := range []string{`{"type":"tool","name":"read"}`, `{"name":"read","type":"tool"}`} {
		options, err := subprocessStreamOptions(map[string]any{"toolChoice": json.RawMessage(sent)}, ai.StreamOptions{})
		if err != nil {
			t.Fatal(err)
		}
		var body []byte
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ = io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"captured","type":"invalid_request_error"}}`)
		}))
		options.APIKey, options.MaxRetries = "k", new(int)
		model := &ai.Model{ID: "m1", Input: []string{"text"}, Capabilities: ai.ModelCapabilities{ContextWindow: 100000, MaxOutputTokens: 1024},
			ProviderMeta: ai.ProviderMetadata{ProviderID: "custom", API: ai.APIOpenAICompletions, BaseURL: server.URL}}
		transcript := ai.NormalizeContext(ai.Context{Messages: []ai.Message{ai.UserMessage{Content: ai.UserText("hi"), Timestamp: 1}}, Tools: tools})
		stream, err := ai.StreamOpenAICompletions(t.Context(), model, transcript, options)
		if err == nil {
			for range stream.Events(t.Context()) {
			}
		}
		server.Close()
		if want := `"tool_choice":` + sent; !strings.Contains(string(body), want) {
			t.Errorf("the request has no %s: %s", want, body)
		}
	}
}
