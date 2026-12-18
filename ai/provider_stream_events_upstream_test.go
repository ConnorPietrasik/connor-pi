package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// providerEventRecorder is the observer the upstream tests push into. The upstream callbacks yield once
// (`await Promise.resolve()`); a blocking Go call has the same ordering effect.
type providerEventRecorder struct {
	mu     sync.Mutex
	events []any
	models []*Model
}

func (r *providerEventRecorder) observe(_ context.Context, data any, model *Model) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, data)
	r.models = append(r.models, model)
	return nil
}

func (r *providerEventRecorder) snapshot() ([]any, []*Model) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]any(nil), r.events...), append([]*Model(nil), r.models...)
}

// decodedJSON is the parsed form of one wire payload: the shape an adapter hands to OnProviderStreamEvent.
func decodedJSON(t *testing.T, raw string) any {
	t.Helper()
	var value any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return value
}

func decodedEvents(t *testing.T, raws ...string) []any {
	t.Helper()
	out := make([]any, len(raws))
	for i, raw := range raws {
		out[i] = decodedJSON(t, raw)
	}
	return out
}

func sseFrames(payloads ...string) string {
	var out strings.Builder
	for _, payload := range payloads {
		fmt.Fprintf(&out, "data: %s\n\n", payload)
	}
	return out.String()
}

func serveSSE(t *testing.T, body string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	return server
}

// assertEventModels checks the model argument of every observed event. Adapters that keep the selected model
// (ModelMetadata) hand it back unchanged, as upstream's toEqual([model, ...]) requires.
func assertEventModels(t *testing.T, got []*Model, want *Model, count int) {
	t.Helper()
	if len(got) != count {
		t.Fatalf("observed %d models, want %d", len(got), count)
	}
	for i, model := range got {
		if !reflect.DeepEqual(model, want) {
			t.Fatalf("event %d model = %#v, want %#v", i, model, want)
		}
	}
}

// assertEventModelIdentity is assertEventModels for adapters whose Go configuration does not retain a Model value.
func assertEventModelIdentity(t *testing.T, got []*Model, want *Model, count int) {
	t.Helper()
	if len(got) != count {
		t.Fatalf("observed %d models, want %d", len(got), count)
	}
	for i, model := range got {
		if model == nil || model.ID != want.ID || model.ProviderMeta.ProviderID != want.ProviderMeta.ProviderID || model.ProviderMeta.API != want.ProviderMeta.API {
			t.Fatalf("event %d model = %#v, want %s/%s", i, model, want.ProviderMeta.ProviderID, want.ID)
		}
	}
}

func helloTranscript() TranscriptContext {
	return userTranscript("hi")
}

func userTranscript(text string) TranscriptContext {
	return NormalizeContext(Context{Messages: []Message{UserMessage{Content: UserText(text), Timestamp: 1}}})
}

// responsesUpstreamContext is the context the upstream Responses tests build: an empty system prompt, one text block, and no tools.
func responsesUpstreamContext() TranscriptContext {
	return NormalizeContext(Context{Messages: []Message{UserMessage{Content: UserContentBlocks{TextContent{Text: "hi"}}}}, Tools: []ToolSchema{}})
}

func sseResponse(body string) *http.Client {
	return &http.Client{Transport: FetchFunction(func(r *http.Request) (*http.Response, error) {
		_, _ = io.Copy(io.Discard, r.Body)
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
}
