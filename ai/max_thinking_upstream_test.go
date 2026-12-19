package ai

import (
	"encoding/json"
	"errors"
	"testing"
)

// captureCatalogPayload uses the provider's production request path and aborts at
// the same onPayload boundary as the upstream catalog tests. No network is used.
func captureCatalogPayload(t *testing.T, provider Provider, opts StreamOptions) map[string]any {
	t.Helper()
	defer func() {
		if err := provider.Close(); err != nil {
			t.Error(err)
		}
	}()
	captured := errors.New("payload captured")
	var payload map[string]any
	opts.OnPayload = func(value any, _ *Model) (any, error) {
		data, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			return nil, err
		}
		return nil, captured
	}
	stream, err := provider.Stream(t.Context(), NormalizeContext(Context{SystemPrompt: "You are a helpful assistant.", Messages: []Message{UserMessage{Content: UserText("Hello")}}}), opts)
	if err != nil && !errors.Is(err, captured) {
		t.Fatal(err)
	}
	if stream != nil {
		_ = stream.Result()
	}
	if payload == nil {
		t.Fatal("onPayload was not called")
	}
	return payload
}
