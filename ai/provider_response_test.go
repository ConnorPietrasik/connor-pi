package ai

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
)

type unreadResponseBody struct{ reads, closes atomic.Int32 }

func (b *unreadResponseBody) Read([]byte) (int, error) { b.reads.Add(1); return 0, io.EOF }
func (b *unreadResponseBody) Close() error             { b.closes.Add(1); return nil }

// Rejection and cancellation happen while the body is still unread. There is no
// detached observer task or body-reader goroutine to outlive the request.
func TestProviderResponseAwaitCancellationAndCleanup(t *testing.T) {
	body := &unreadResponseBody{}
	provider := &openAIProvider{cfg: OpenAIConfig{Model: "probe", BaseURL: "http://probe.invalid"}, client: &http.Client{Transport: openAITestRoundTripperFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: body}, nil
	})}}
	entered := make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	finished := make(chan error, 1)
	go func() {
		stream, err := provider.Stream(ctx, piMessagesTestContext(), StreamOptions{OnResponse: func(ctx context.Context, _ ProviderResponse, _ *Model) error {
			close(entered)
			<-ctx.Done()
			return ctx.Err()
		}})
		finished <- awaitProviderFailure(t, stream, err)
	}()
	<-entered
	if body.reads.Load() != 0 {
		t.Fatal("body consumed before observer completion")
	}
	select {
	case err := <-finished:
		t.Fatalf("terminal result completed before observer: %v", err)
	default:
	}
	cancel()
	if err := <-finished; err == nil || err.Error() != context.Canceled.Error() {
		t.Fatalf("cancel = %v", err)
	}
	if body.reads.Load() != 0 || body.closes.Load() != 1 {
		t.Fatalf("body reads/closes = %d/%d", body.reads.Load(), body.closes.Load())
	}
}

func TestCodexResponseObservesEachRetry(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "0")
		if attempts.Add(1) == 1 {
			w.WriteHeader(429)
			return
		}
		w.WriteHeader(200)
	}))
	defer server.Close()
	provider := NewOpenAICodexResponsesProvider(OpenAICodexResponsesConfig{APIKey: codexTestToken(t, "acct"), Model: "probe", BaseURL: server.URL})
	defer func() { _ = provider.Close() }()
	var statuses []int
	stream, err := provider.Stream(WithProviderMaxRetries(t.Context(), 1), piMessagesTestContext(), StreamOptions{Transport: TransportSSE, OnResponse: func(_ context.Context, r ProviderResponse, _ *Model) error {
		statuses = append(statuses, r.Status)
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	_ = stream.Result()
	if !reflect.DeepEqual(statuses, []int{429, 200}) {
		t.Fatalf("responses = %v", statuses)
	}
}

func BenchmarkProviderResponseObserver(b *testing.B) {
	response := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}, "X-Request-Id": {"probe"}, "X-RateLimit-Remaining": {"120"}, "Set-Cookie": {"a=1", "b=2"}}}
	model := &Model{ID: "probe"}
	options := StreamOptions{OnResponse: func(context.Context, ProviderResponse, *Model) error { return nil }}
	b.ReportAllocs()
	for b.Loop() {
		if err := observeProviderResponse(b.Context(), options, response, model); err != nil {
			b.Fatal(err)
		}
	}
}

func TestFauxResponseObservationPrecedesFactoryAndEmptyQueue(t *testing.T) {
	provider := NewFauxProvider(FauxConfig{})
	var order []string
	provider.SetResponses([]FauxResponseStep{FauxFactoryStep(func(TranscriptContext, StreamOptions, *FauxProviderState, *Model) (AssistantMessage, error) {
		order = append(order, "factory")
		return FauxResponse{}.AssistantMessage(), nil
	})})
	for range 2 {
		stream, err := provider.Stream(t.Context(), piMessagesTestContext(), StreamOptions{OnResponse: func(_ context.Context, r ProviderResponse, _ *Model) error {
			if r.Status != 200 || r.Headers == nil || len(r.Headers) != 0 {
				t.Errorf("faux response = %#v", r)
			}
			order = append(order, "response")
			return nil
		}})
		if err != nil {
			t.Fatal(err)
		}
		_ = stream.Result()
	}
	if !reflect.DeepEqual(order, []string{"response", "factory", "response"}) {
		t.Fatalf("order = %v", order)
	}
}
