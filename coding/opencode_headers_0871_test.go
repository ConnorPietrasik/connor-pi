package coding

// Request headers pass through the request-options wrapper unchanged: no
// provider-specific session header is fabricated.

import (
	"context"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

func streamOpenCodeAttribution(t *testing.T, providerID string, options ai.StreamOptions) ai.ProviderHeaders {
	t.Helper()
	capture := &attributionCaptureProvider{}
	provider := newRequestOptionsProvider(capture, providerID, nil)
	if _, err := provider.Stream(context.Background(), ai.NormalizeContext(ai.Context{}), options); err != nil {
		t.Fatal(err)
	}
	return capture.options.Headers
}

func TestOpenCodeSessionHeaderPreservesCaseInsensitiveCallerOverride(t *testing.T) {
	for _, override := range []*string{new("caller-value"), nil} {
		headers := streamOpenCodeAttribution(t, "opencode", ai.StreamOptions{
			SessionID: "generated-value",
			Headers:   ai.ProviderHeaders{"X-OpenCode-Session": override},
		})
		if _, generated := headers["x-opencode-session"]; generated {
			t.Fatalf("generated session header survived caller override: %#v", headers)
		}
		value, present := headers["X-OpenCode-Session"]
		if !present || (override == nil) != (value == nil) || (override != nil && *value != *override) {
			t.Fatalf("caller override = %#v, want %v", headers, override)
		}
	}
}

func TestOpenCodeSessionHeaderIsNotFabricatedWithoutSessionID(t *testing.T) {
	headers := streamOpenCodeAttribution(t, "opencode", ai.StreamOptions{Headers: ai.ProviderHeadersFromStrings(map[string]string{"x-custom": "value"})})
	if len(headers) != 1 || headers["x-custom"] == nil || *headers["x-custom"] != "value" {
		t.Fatalf("headers = %#v, want only x-custom", headers)
	}
}

type attributionCaptureProvider struct {
	options ai.StreamOptions
}

func (provider *attributionCaptureProvider) ID() string   { return "capture" }
func (provider *attributionCaptureProvider) Close() error { return nil }
func (provider *attributionCaptureProvider) Stream(_ context.Context, _ ai.TranscriptContext, options ai.StreamOptions) (*ai.AssistantMessageEventStream, error) {
	provider.options = options
	stream := ai.NewAssistantMessageEventStream()
	message := &ai.AssistantMessage{StopReason: ai.StopReasonStop}
	if err := stream.Push(ai.StartEvent{Partial: message}); err != nil {
		return nil, err
	}
	if err := stream.Push(ai.DoneEvent{Reason: ai.StopReasonStop, Message: message}); err != nil {
		return nil, err
	}
	return stream, nil
}
