package ai

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type codexWSRequest struct {
	Connection int
	Body       map[string]any
}
type codexWSPeer struct {
	server   *httptest.Server
	mu       sync.Mutex
	headers  []http.Header
	requests []codexWSRequest
	closed   chan int
	fetches  int
	reply    func(int, int, map[string]any) []string
}

func newCodexWSPeer(t *testing.T, reply func(int, int, map[string]any) []string) *codexWSPeer {
	t.Helper()
	peer := &codexWSPeer{closed: make(chan int, 16), reply: reply}
	peer.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !websocket.IsWebSocketUpgrade(r) {
			peer.mu.Lock()
			peer.fetches++
			peer.mu.Unlock()
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprint(w, codexUpstreamSSE("completed", nil))
			return
		}
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		peer.mu.Lock()
		peer.headers = append(peer.headers, r.Header.Clone())
		connection := len(peer.headers)
		peer.mu.Unlock()
		defer func() { peer.closed <- connection }()
		for {
			var body map[string]any
			if err := conn.ReadJSON(&body); err != nil {
				return
			}
			peer.mu.Lock()
			peer.requests = append(peer.requests, codexWSRequest{connection, body})
			index := len(peer.requests)
			peer.mu.Unlock()
			for _, frame := range reply(index, connection, body) {
				if frame == "close" {
					return
				}
				if err := conn.WriteMessage(websocket.TextMessage, []byte(frame)); err != nil {
					return
				}
			}
		}
	}))
	t.Cleanup(func() {
		CloseOpenAICodexWebSocketSessions()
		ResetOpenAICodexWebSocketDebugStats()
		peer.server.Close()
	})
	return peer
}
func (peer *codexWSPeer) provider(t *testing.T, account string) *openAIResponsesProvider {
	t.Helper()
	return NewOpenAICodexResponsesProvider(OpenAICodexResponsesConfig{APIKey: codexTestToken(t, account), Model: "gpt-5.1-codex", ProviderID: "openai-codex", BaseURL: peer.server.URL}).(*openAIResponsesProvider)
}
func (peer *codexWSPeer) snapshot() ([]http.Header, []codexWSRequest, int) {
	peer.mu.Lock()
	defer peer.mu.Unlock()
	return append([]http.Header(nil), peer.headers...), append([]codexWSRequest(nil), peer.requests...), peer.fetches
}
func codexWSTerminal(id string) string {
	return fmt.Sprintf(`{"type":"response.completed","response":{"id":%q,"status":"completed","usage":{"input_tokens":5,"output_tokens":3,"total_tokens":8}}}`, id)
}
func codexWSHello(id, text string) []string {
	return []string{fmt.Sprintf(`{"type":"response.created","response":{"id":%q}}`, id), `{"type":"response.output_item.added","output_index":0,"item":{"type":"message","id":"msg_1","role":"assistant","status":"in_progress","content":[]}}`, fmt.Sprintf(`{"type":"response.output_item.done","output_index":0,"item":{"type":"message","id":"msg_1","role":"assistant","status":"completed","content":[{"type":"output_text","text":%q}]}}`, text), codexWSTerminal(id)}
}
func codexWSResult(t *testing.T, provider Provider, transcript TranscriptContext, opts StreamOptions) (*AssistantMessage, []AssistantEventType) {
	t.Helper()
	stream, err := provider.Stream(t.Context(), transcript, opts)
	if err != nil {
		t.Fatal(err)
	}
	var types []AssistantEventType
	for event := range stream.Events(t.Context()) {
		types = append(types, event.EventType())
	}
	return stream.Result(), types
}
func TestCodexWebSocketTimeoutsUpstream(t *testing.T) {
	for _, tc := range []struct {
		name             string
		connect, started bool
	}{
		// .upstream/v0.87.1/packages/ai/test/openai-codex-stream.test.ts:1580
		{"falls back to SSE when websocket connect does not open before the connect timeout", true, false},
		// .upstream/v0.87.1/packages/ai/test/openai-codex-stream.test.ts:1725
		{"falls back to SSE when a websocket is idle before the first event", false, false},
		// .upstream/v0.87.1/packages/ai/test/openai-codex-stream.test.ts:1827
		{"errors when a websocket is idle after the stream started", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session := "ws-idle-before-start"
			if tc.connect {
				session = "ws-connect-timeout"
			}
			if tc.started {
				session = ""
			}
			var mu sync.Mutex
			fetches, sends := 0, 0
			release := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !websocket.IsWebSocketUpgrade(r) {
					mu.Lock()
					fetches++
					mu.Unlock()
					w.Header().Set("Content-Type", "text/event-stream")
					_, _ = fmt.Fprint(w, codexUpstreamSSE("completed", nil))
					return
				}
				if tc.connect {
					<-release
					return
				}
				conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
				if err != nil {
					return
				}
				defer conn.Close()
				if _, _, err := conn.ReadMessage(); err != nil {
					return
				}
				mu.Lock()
				sends++
				mu.Unlock()
				if tc.started {
					_ = conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"response.output_item.added","item":{"type":"message","id":"msg_1","role":"assistant","status":"in_progress","content":[]}}`))
				}
				<-release
			}))
			defer server.Close()
			defer close(release)
			defer CloseOpenAICodexWebSocketSessions(session)
			defer ResetOpenAICodexWebSocketDebugStats(session)
			provider := NewOpenAICodexResponsesProvider(OpenAICodexResponsesConfig{APIKey: codexTestToken(t, "acc_test"), Model: "gpt-5.1-codex", ProviderID: "openai-codex", BaseURL: server.URL})
			options := StreamOptions{Transport: TransportAuto, SessionID: session, TimeoutMs: new(50)}
			if tc.connect {
				options.TimeoutMs = new(300000)
				options.WebSocketConnectTimeoutMs = new(50)
			}
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			stream, err := provider.Stream(ctx, codexUpstreamContext(), options)
			if err != nil {
				t.Fatal(err)
			}
			result := stream.Result()
			mu.Lock()
			gotFetches, gotSends := fetches, sends
			mu.Unlock()
			stats := GetOpenAICodexWebSocketDebugStats(session)
			if tc.started {
				if result.StopReason != StopReasonError || result.ErrorMessage != "WebSocket idle timeout after 50ms" || gotFetches != 0 {
					t.Fatalf("result=%#v fetches=%d", result, gotFetches)
				}
			} else {
				if codexUpstreamText(result) != "Hello" || gotFetches != 1 || stats == nil || stats.WebSocketFailures != 1 || stats.SSEFallbacks != 1 || !stats.WebSocketFallbackActive {
					t.Fatalf("result=%#v fetches=%d stats=%#v", result, gotFetches, stats)
				}
				if tc.connect {
					if stats.LastWebSocketError != "WebSocket connect timeout after 50ms" {
						t.Fatal(stats.LastWebSocketError)
					}
				} else if gotSends != 1 {
					t.Fatalf("sent=%d", gotSends)
				}
			}
		})
	}
}

// A failing OnProviderStreamEvent callback ends the request. It is not a transport failure, so neither the WebSocket reconnect nor the SSE fallback runs
// (openai-codex-responses.ts ProviderStreamEventCallbackError, isCodexNonTransportError).
func TestCodexProviderStreamEventCallbackFailureSkipsTransportRecovery(t *testing.T) {
	peer := newCodexWSPeer(t, func(int, int, map[string]any) []string { return codexWSHello("resp_1", "Hello") })
	callbackFailure := errors.New("observer rejected the event")
	result, _ := codexWSResult(t, peer.provider(t, "acc_test"), codexUpstreamContext(), StreamOptions{Transport: TransportAuto, SessionID: "callback-failure", OnProviderStreamEvent: func(context.Context, any, *Model) error { return callbackFailure }})
	headers, bodies, fetches := peer.snapshot()
	if result.StopReason != StopReasonError || !strings.Contains(result.ErrorMessage, callbackFailure.Error()) {
		t.Fatalf("result = %#v", result)
	}
	if len(headers) != 1 || len(bodies) != 1 || fetches != 0 {
		t.Fatalf("connections=%d requests=%d sse fetches=%d, want one WebSocket request and no fallback", len(headers), len(bodies), fetches)
	}
}
