package ai

import "net/http"

// roundTripFunc adapts a function to http.RoundTripper for test transports.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

// simpleTestContext is a one-message transcript for provider tests that do not
// care about the request body.
func simpleTestContext() TranscriptContext {
	return NormalizeContext(Context{Messages: []Message{UserMessage{Content: UserText("hi"), Timestamp: 1}}})
}
