// SPDX-License-Identifier: MIT

package ai

import (
	"encoding/json"
	"errors"
	"testing"
)

// captureUpstreamPayloadCall runs call with an OnPayload hook that captures the request body and stops the stream, and returns that body.
func captureUpstreamPayloadCall(t *testing.T, call func(StreamOptions) (*AssistantMessageEventStream, error), options StreamOptions) map[string]json.RawMessage {
	t.Helper()
	captured := errors.New("payload captured")
	var payload map[string]json.RawMessage
	options.OnPayload = func(value any, _ *Model) (any, error) {
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(encoded, &payload); err != nil {
			return nil, err
		}
		return nil, captured
	}
	stream, err := call(options)
	if err != nil && !errors.Is(err, captured) {
		t.Fatal(err)
	}
	if stream != nil {
		stream.Result()
	}
	if payload == nil {
		t.Fatal("onPayload was not called")
	}
	return payload
}
