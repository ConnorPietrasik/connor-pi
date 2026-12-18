package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// The upstream suite uses live Anthropic. This fixture preserves its model,
// prompts, RPC process and persistence path, replacing only the remote server.
// Small replies use keepRecentTokens=1 so manual compaction has a compactable prefix.
type upstreamRPC struct {
	p           *rpcProcess
	seen        []rpcRecord
	next        int
	agentDir    string
	mu          sync.Mutex
	requests    []json.RawMessage
	release     chan struct{}
	releaseOnce sync.Once
	started     chan struct{}
	startedOnce sync.Once
}

func newUpstreamRPC(t *testing.T, blocked bool, args ...string) *upstreamRPC {
	t.Helper()
	f := &upstreamRPC{release: make(chan struct{}), started: make(chan struct{})}
	if !blocked {
		f.unblock()
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		f.mu.Lock()
		f.requests = append(f.requests, append(json.RawMessage(nil), body...))
		f.mu.Unlock()
		f.startedOnce.Do(func() { close(f.started) })
		select {
		case <-f.release:
		case <-r.Context().Done():
			return
		}
		if strings.Contains(string(body), "fail-12119") {
			// A provider error: the turn ends with an empty assistant message whose stopReason is "error".
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"400 invalid_request_error","type":"invalid_request_error"}}`)
			return
		}
		var request struct {
			Messages []struct {
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
		}
		if err := json.Unmarshal(body, &request); err != nil {
			t.Error(err)
			return
		}
		text := "hello"
		if bytes := string(body); strings.Contains(bytes, "test123") {
			text = "test123"
		}
		if strings.Contains(string(body), "Create a structured context checkpoint summary") {
			text = "## Goal\nContinue the conversation.\n## Progress\nSaid hello."
		}
		if strings.Contains(string(body), "What was the exact output of the echo command") {
			// Read the value from the actual provider payload, not a fixture variable.
			// A dropped bash context must produce the wrong answer and fail the test.
			text = "missing bash context"
			for _, message := range request.Messages {
				var blocks []map[string]any
				_ = json.Unmarshal(message.Content, &blocks)
				for _, block := range blocks {
					s, _ := block["text"].(string)
					for line := range strings.SplitSeq(s, "\n") {
						if strings.HasPrefix(line, "unique-") {
							text = line
						}
					}
				}
			}
		}
		// An openai-completions stream: this fork builds no provider for the anthropic-messages API the
		// fixture used to speak, and openai-completions is what a local server speaks.
		w.Header().Set("Content-Type", "text/event-stream")
		encoded, _ := json.Marshal(text)
		_, _ = fmt.Fprintf(w, "data: {\"id\":\"chatcmpl_fixture\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"fixture\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"\"},\"finish_reason\":null}]}\n\ndata: {\"id\":\"chatcmpl_fixture\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"fixture\",\"choices\":[{\"index\":0,\"delta\":{\"content\":%s},\"finish_reason\":null}]}\n\ndata: {\"id\":\"chatcmpl_fixture\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"fixture\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":25,\"completion_tokens\":12,\"total_tokens\":37}}\n\ndata: [DONE]\n\n", encoded)
	}))
	t.Cleanup(server.Close)
	home := t.TempDir()
	f.agentDir = filepath.Join(home, "agent")
	if err := os.MkdirAll(f.agentDir, 0700); err != nil {
		t.Fatal(err)
	}
	models := map[string]any{"providers": map[string]any{"fixture": map[string]any{"baseUrl": server.URL, "api": "openai-completions", "apiKey": "fixture-key", "models": []any{map[string]any{"id": "claude-sonnet-4-5", "name": "Claude Sonnet 4.5", "reasoning": true, "contextWindow": 200000, "maxTokens": 8192}}}}}
	for name, value := range map[string]any{"models.json": models, "settings.json": map[string]any{"compaction": map[string]any{"enabled": false, "keepRecentTokens": 1}, "retry": map[string]any{"enabled": false}}} {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(f.agentDir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	f.p = startRPCProcessAt(t, t.TempDir(), []string{"HOME=" + home, "PIG_HOME=" + home, "PIG_CODING_AGENT_DIR=" + f.agentDir, "PIG_TEST_FAUX=", "OPENAI_API_KEY="}, append([]string{"--offline", "--no-extensions", "--no-skills", "--no-context-files", "--system-prompt", "Test", "--provider", "fixture", "--model", "claude-sonnet-4-5"}, args...)...)
	t.Cleanup(f.unblock)
	return f
}

func (f *upstreamRPC) waitForProviderRequest() {
	f.p.t.Helper()
	select {
	case <-f.started:
	case <-time.After(f.p.budget):
		f.p.t.Fatal("provider request did not start")
	}
}

func (f *upstreamRPC) unblock() { f.releaseOnce.Do(func() { close(f.release) }) }
func (f *upstreamRPC) await(what string, done func(rpcRecord) bool) {
	f.p.t.Helper()
	f.p.await(what, func(r rpcRecord) bool { f.seen = append(f.seen, r); return done(r) })
}
func (f *upstreamRPC) response(id string) rpcRecord {
	f.p.t.Helper()
	var response rpcRecord
	f.await(id, func(r rpcRecord) bool {
		if r["type"] == "response" && r["id"] == id {
			response = r
			return true
		}
		return false
	})
	return response
}
func (f *upstreamRPC) command(typ string, fields rpcRecord) rpcRecord {
	f.p.t.Helper()
	f.next++
	id := fmt.Sprintf("request-%d", f.next)
	if fields == nil {
		fields = rpcRecord{}
	}
	fields["type"] = typ
	fields["id"] = id
	f.p.sendJSON(fields)
	r := f.response(id)
	if r["success"] != true {
		f.p.t.Fatalf("%s: %#v", typ, r)
	}
	data, _ := r["data"].(map[string]any)
	return data
}
func (f *upstreamRPC) prompt(text string) []rpcRecord {
	f.p.t.Helper()
	start := len(f.seen)
	f.command("prompt", rpcRecord{"message": text})
	f.await("settled", func(r rpcRecord) bool { return r["type"] == "agent_settled" })
	return f.seen[start:]
}
func (f *upstreamRPC) finish() {
	f.p.t.Helper()
	f.p.closeInput()
	timer := time.NewTimer(f.p.budget)
	defer timer.Stop()
	for {
		select {
		case r, ok := <-f.p.records:
			if !ok {
				if err := f.p.outputError(); err != nil {
					f.p.t.Fatal(err)
				}
				f.p.waitForExit("after draining all responses")
				return
			}
			f.seen = append(f.seen, r)
		case <-timer.C:
			f.p.t.Fatal("RPC output did not close")
		}
	}
}
func (f *upstreamRPC) diskEntries() []rpcRecord {
	f.p.t.Helper()
	var files []string
	err := filepath.WalkDir(filepath.Join(f.agentDir, "sessions"), func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".jsonl") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		f.p.t.Fatal(err)
	}
	if len(files) != 1 {
		f.p.t.Fatalf("session files=%v", files)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		f.p.t.Fatal(err)
	}
	var entries []rpcRecord
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		var entry rpcRecord
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			f.p.t.Fatal(err)
		}
		entries = append(entries, entry)
	}
	return entries
}
