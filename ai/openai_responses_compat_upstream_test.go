package ai

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func captureResponsesCompat(t *testing.T, cfg OpenAIResponsesConfig, request Context, options StreamOptions, reply string) (map[string]json.RawMessage, http.Header, *AssistantMessage) {
	t.Helper()
	var payload map[string]json.RawMessage
	var headers http.Header
	p := NewOpenAIResponsesProvider(cfg).(*openAIResponsesProvider)
	p.client = &http.Client{Transport: openAITestRoundTripperFunc(func(r *http.Request) (*http.Response, error) {
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			return nil, err
		}
		headers = r.Header.Clone()
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})}
	stream, err := p.Stream(t.Context(), NormalizeContext(request), options)
	if err != nil {
		t.Fatal(err)
	}
	return payload, headers, stream.Result()
}
