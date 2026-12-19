package cli

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

const opencodeGoTestKey = "oc_sk_test"

// providerRequest is the part of a provider request these tests check.
type providerRequest struct {
	path, authorization, apiKey string
}

// writeOpencodeGoAuth stores an opencode-go API key in dir/auth.json and, when
// baseURL is set, points the provider at it through models.json.
func writeOpencodeGoAuth(t *testing.T, dir, baseURL string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "auth.json"), []byte(`{"opencode-go":{"type":"api_key","key":"`+opencodeGoTestKey+`"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if baseURL == "" {
		return
	}
	config := `{"providers":{"opencode-go":{"baseUrl":"` + baseURL + `"}}}`
	if err := os.WriteFile(filepath.Join(dir, "models.json"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
}

// recordingProviderServer answers every request with an empty event stream and
// records the first request.
func recordingProviderServer(t *testing.T) (*httptest.Server, <-chan providerRequest) {
	t.Helper()
	requests := make(chan providerRequest, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case requests <- providerRequest{path: r.URL.Path, authorization: r.Header.Get("Authorization"), apiKey: r.Header.Get("x-api-key")}:
		default:
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(server.Close)
	return server, requests
}

// streamOnce sends one user turn through model and returns the request the
// provider received.
func streamOnce(t *testing.T, model *ai.Model, requests <-chan providerRequest) providerRequest {
	t.Helper()
	transcript := ai.NormalizeContext(ai.Context{Messages: []ai.Message{ai.UserMessage{Content: ai.UserText("hi")}}})
	stream, err := model.Provider.Stream(context.Background(), transcript, ai.StreamOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for range stream.Events(context.Background()) {
	}
	select {
	case got := <-requests:
		return got
	default:
		t.Fatal("no request reached the provider")
		return providerRequest{}
	}
}

// assertStoredKeySent checks that the stored opencode-go key authenticated
// the request, as a bearer token or an Anthropic x-api-key header.
func assertStoredKeySent(t *testing.T, got providerRequest) {
	t.Helper()
	if got.authorization != "Bearer "+opencodeGoTestKey && got.apiKey != opencodeGoTestKey {
		t.Fatalf("stored key not sent: Authorization=%q x-api-key=%q", got.authorization, got.apiKey)
	}
}
