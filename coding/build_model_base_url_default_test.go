package coding

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	icodingagent "github.com/Pi-in-Go/PiG/internal/codingagent"
)

// firstRequestURL is the URL of the first request model sends, and the error
// Stream returns. The transport of the test answers it, so nothing leaves the
// process.
func firstRequestURL(t *testing.T, model *ai.Model) (string, error) {
	t.Helper()
	var target string
	fetch := &http.Client{Transport: compatTransport(func(request *http.Request) (*http.Response, error) {
		if target == "" {
			target = request.URL.String()
		}
		return &http.Response{StatusCode: http.StatusBadRequest, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"fixture"}}`))}, nil
	})}
	stream, err := model.Provider.Stream(t.Context(), ai.NormalizeContext(ai.Context{Messages: []ai.Message{}}), ai.StreamOptions{Fetch: fetch})
	if err != nil {
		return target, err
	}
	stream.Result()
	return target, nil
}

// No provider id has a base URL of its own, and the provider applies no
// default host: a model whose entry states no base URL is refused at request
// time, never sent to https://api.openai.com/v1. OLLAMA_HOST is read nowhere,
// so a provider id of ollama without a base URL is refused like any other.
func TestBuildModelGivesTheProviderIDOllamaNoBaseURLOfItsOwn(t *testing.T) {
	for _, tc := range []struct {
		name, provider, baseURL, ollamaHost, want string
		wantErr                                   bool
	}{
		{name: "ollama without a base URL", provider: "ollama", wantErr: true},
		{name: "ollama without a base URL, OLLAMA_HOST set", provider: "ollama", ollamaHost: "http://127.0.0.1:9/host/v1", wantErr: true},
		{name: "ollama with a base URL, OLLAMA_HOST set", provider: "ollama", baseURL: "http://127.0.0.1:9/own/v1", ollamaHost: "http://127.0.0.1:9/host/v1", want: "http://127.0.0.1:9/own/v1/chat/completions"},
		{name: "another OpenAI-compatible provider without a base URL, OLLAMA_HOST set", provider: "mylocal", ollamaHost: "http://127.0.0.1:9/host/v1", wantErr: true},
		{name: "another OpenAI-compatible provider with a base URL", provider: "mylocal", baseURL: "http://127.0.0.1:9/own/v1", want: "http://127.0.0.1:9/own/v1/chat/completions"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearProviderEnvKeys(t)
			dir := t.TempDir()
			t.Setenv("HOME", dir)
			t.Setenv("PIG_HOME", t.TempDir())
			t.Setenv("OLLAMA_HOST", tc.ollamaHost)
			services, err := CreateAgentSessionServices(CreateAgentSessionServicesOptions{CWD: dir, AgentDir: dir})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(services.Close)
			entry := icodingagent.ModelEntry{API: string(ai.APIOpenAICompletions), BaseURL: tc.baseURL, APIKey: "fixture-key"}
			fromEntry, err := BuildModelFromEntry(tc.provider, "m1", entry, services)
			if err != nil {
				t.Fatal(err)
			}
			got, streamErr := firstRequestURL(t, fromEntry)
			if tc.wantErr {
				if streamErr == nil {
					t.Errorf("Stream sent a request to %q, want a no-base-URL refusal", got)
				}
				if got != "" {
					t.Errorf("Stream sent a request to %q, want none", got)
				}
			} else if streamErr != nil {
				t.Errorf("Stream: %v", streamErr)
			} else if got != tc.want {
				t.Errorf("BuildModelFromEntry: the request went to %q, want %q", got, tc.want)
			}
			if tc.baseURL != "" {
				return
			}
			// The spec form builds only a model some list names; no models.json names this provider's model, so the spec form has no model (and no host to send a key to).
			if fromSpec, err := BuildModel(tc.provider+"/m1", services); fromSpec != nil || err == nil || err.Error() != "Model not found: "+tc.provider+"/m1" {
				t.Errorf("BuildModel = %v, %v; want no model and Pi's 'Model not found'", fromSpec, err)
			}
		})
	}
}

// A bare model spec names no provider and is refused, not sent to openai.
func TestBuildModelRefusesABareSpec(t *testing.T) {
	dir := t.TempDir()
	services, err := CreateAgentSessionServices(CreateAgentSessionServicesOptions{CWD: dir, AgentDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(services.Close)
	if model, err := BuildModel("m1", services); model != nil || err == nil || !strings.Contains(err.Error(), "no provider") {
		t.Errorf("BuildModel(%q) = %v, %v; want a no-provider refusal", "m1", model, err)
	}
}
