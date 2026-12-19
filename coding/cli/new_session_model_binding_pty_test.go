//go:build linux

package cli

import (
	"encoding/json"
	"fmt"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// modelCallRecorder is the provider endpoint of the test: it records each chat completion request and answers it with a streamed reply naming its number.
type modelCallRecorder struct {
	mu       sync.Mutex
	requests []modelCallRequest
}

type modelCallRequest struct{ Path, Authorization, Model string }

func (r *modelCallRecorder) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	var body struct {
		Model string `json:"model"`
	}
	_ = json.NewDecoder(req.Body).Decode(&body)
	r.mu.Lock()
	r.requests = append(r.requests, modelCallRequest{Path: req.URL.Path, Authorization: req.Header.Get("Authorization"), Model: body.Model})
	n := len(r.requests)
	r.mu.Unlock()
	w.Header().Set("Content-Type", "text/event-stream")
	_, _ = fmt.Fprintf(w, "data: {\"id\":\"c%d\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":%q,\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"ANSWER-NUMBER-%d\"},\"finish_reason\":null}]}\n\n", n, body.Model, n)
	_, _ = fmt.Fprintf(w, "data: {\"id\":\"c%d\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":%q,\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":3,\"total_tokens\":8}}\n\n", n, body.Model)
	_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
}

func (r *modelCallRecorder) all() []modelCallRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]modelCallRequest(nil), r.requests...)
}

// waitForScreen waits until the terminal output after mark holds needle.
func waitForScreen(t *testing.T, o *ptyOutput, mark int, needle, what string) {
	t.Helper()
	deadline := time.Now().Add(testbudget.Wait(t))
	for !strings.Contains(string(o.since(mark)), needle) {
		if time.Now().After(deadline) {
			t.Fatalf("%s: the screen never showed %q; tail: %q", what, needle, tail(o.since(mark), 1500))
		}
		time.Sleep(50 * time.Millisecond)
	}
}
