package ai

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
)

type stubProviderError struct {
	status  *int
	headers http.Header
	msg     string
}

func (e stubProviderError) Error() string                { return e.msg }
func (e stubProviderError) ProviderStatus() *int         { return e.status }
func (e stubProviderError) ProviderHeaders() http.Header { return e.headers }

func TestRetryProviderRequestErrorResponses(t *testing.T) {
	t.Run("reports each failed attempt status and headers before retrying", func(t *testing.T) {
		var responses []ProviderResponse
		calls := 0
		res, err := RetryProviderRequest(t.Context(), func() (string, error) {
			calls++
			switch calls {
			case 1:
				return "", stubProviderError{status: new(429), headers: http.Header{"Retry-After-Ms": {"0"}}, msg: "429"}
			case 2:
				return "", stubProviderError{status: new(503), headers: http.Header{"Retry-After-Ms": {"0"}}, msg: "503"}
			default:
				return "ok", nil
			}
		}, ProviderRetryOptions{
			MaxRetries: new(2),
			OnErrorResponse: func(r ProviderResponse) error {
				responses = append(responses, r)
				return nil
			},
		})
		if err != nil || res != "ok" {
			t.Fatalf("res=%q err=%v", res, err)
		}
		if len(responses) != 2 || responses[0].Status != 429 || responses[1].Status != 503 {
			t.Fatalf("responses = %#v", responses)
		}
	})

	t.Run("reports final non-retryable failure", func(t *testing.T) {
		var responses []ProviderResponse
		wantErr := stubProviderError{status: new(400), headers: http.Header{"X-Request-Id": {"req-1"}}, msg: "400"}
		_, err := RetryProviderRequest(t.Context(), func() (string, error) {
			return "", wantErr
		}, ProviderRetryOptions{
			MaxRetries: new(2),
			OnErrorResponse: func(r ProviderResponse) error {
				responses = append(responses, r)
				return nil
			},
		})
		if err == nil || err.Error() != wantErr.Error() {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
		if len(responses) != 1 || responses[0].Status != 400 || responses[0].Headers["x-request-id"] != "req-1" {
			t.Fatalf("responses = %#v", responses)
		}
	})

	t.Run("does not report failures without HTTP status", func(t *testing.T) {
		called := false
		_, err := RetryProviderRequest(t.Context(), func() (string, error) {
			return "", context.DeadlineExceeded
		}, ProviderRetryOptions{
			OnErrorResponse: func(ProviderResponse) error {
				called = true
				return nil
			},
		})
		if err == nil || called {
			t.Fatalf("err=%v called=%v", err, called)
		}
	})

	t.Run("fails immediately when callback returns error", func(t *testing.T) {
		calls := 0
		cbErr := context.Canceled
		_, err := RetryProviderRequest(t.Context(), func() (string, error) {
			calls++
			return "", stubProviderError{status: new(429), headers: http.Header{"Retry-After-Ms": {"0"}}, msg: "429"}
		}, ProviderRetryOptions{
			MaxRetries:      new(2),
			OnErrorResponse: func(ProviderResponse) error { return cbErr },
		})
		if !errors.Is(err, cbErr) || calls != 1 {
			t.Fatalf("err=%v calls=%d", err, calls)
		}
	})

	t.Run("does not report failure after context cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		called := false
		_, err := RetryProviderRequest(ctx, func() (string, error) {
			cancel()
			return "", stubProviderError{status: new(429), msg: "429"}
		}, ProviderRetryOptions{
			OnErrorResponse: func(ProviderResponse) error {
				called = true
				return nil
			},
		})
		if err == nil || called {
			t.Fatalf("err=%v called=%v", err, called)
		}
	})
}

type failingBodyRoundTripper struct {
	status  int
	headers http.Header
}

func (rt failingBodyRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: rt.status,
		Status:     http.StatusText(rt.status),
		Header:     rt.headers,
		Body:       io.NopCloser(errReader{err: errors.New("body stream failed")}),
	}, nil
}

type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }

func TestPostClassifierRequestReportsErrorResponseBeforeBodyFails(t *testing.T) {
	var responses []ProviderResponse
	client := &http.Client{Transport: failingBodyRoundTripper{
		status:  503,
		headers: http.Header{"Retry-After": {"7"}},
	}}
	model := ClassifierModel{ID: "test-cls", Provider: "radius", BaseURL: "https://api.example.test"}
	_, err := PostClassifierRequest(t.Context(), "Pi Classifier", "https://api.example.test/classify", model, map[string]any{"x": 1}, ClassifierOptions{
		APIKey:     "radius-key",
		MaxRetries: new(0),
		Fetch:      client,
		OnResponse: func(r ProviderResponse, _ ClassifierModel) error {
			responses = append(responses, r)
			return nil
		},
	}, nil)
	if err == nil {
		t.Fatal("expected error from failing body")
	}
	if len(responses) != 1 || responses[0].Status != 503 || responses[0].Headers["retry-after"] != "7" {
		t.Fatalf("responses = %#v, want 503 with retry-after=7", responses)
	}
}
