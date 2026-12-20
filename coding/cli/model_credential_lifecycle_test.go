package cli

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// Pi 0.87.1 packages/ai/src/models.ts:628 deletes the credential on logout; auth/resolve.ts:87-109 then uses ambient auth on the next request. The already-built startup provider must not retain the deleted key as its fallback.
func TestBuildModelLogoutFallsBackToEnv(t *testing.T) {
	for _, apiKind := range []ai.API{ai.APIOpenAICompletions, ai.APIOpenAIResponses} {
		for _, credentialType := range []ai.CredentialType{ai.CredentialAPIKey, ai.CredentialOAuth} {
			t.Run(string(apiKind)+"/"+string(credentialType), func(t *testing.T) {
				t.Setenv("MYCO_API_KEY", "env-key")
				headers := make(chan string, 1)
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					key := r.Header.Get("Authorization")
					headers <- strings.TrimPrefix(key, "Bearer ")
					w.Header().Set("Content-Type", "text/event-stream")
					switch apiKind {
					case ai.APIOpenAIResponses:
						_, _ = io.WriteString(w, "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp\",\"status\":\"completed\",\"output\":[],\"usage\":{\"input_tokens\":1,\"output_tokens\":0}}}\n\n")
					default:
						_, _ = io.WriteString(w, "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
					}
				}))
				defer server.Close()
				dir := t.TempDir()
				config := `{"providers":{"myco":{"baseUrl":"` + server.URL + `","apiKey":"$MYCO_API_KEY","api":"` + string(apiKind) + `","models":[{"id":"m1"}]}}}`
				if err := os.WriteFile(filepath.Join(dir, "models.json"), []byte(config), 0o600); err != nil {
					t.Fatal(err)
				}
				auth, err := ai.NewAuthStorage(filepath.Join(dir, "auth.json"))
				if err != nil {
					t.Fatal(err)
				}
				credential := ai.Credential{Type: credentialType, Key: "stored-key", Access: "stored-key", Refresh: "refresh", Expires: time.Now().Add(time.Hour).UnixMilli()}
				if err := auth.Set("myco", credential); err != nil {
					t.Fatal(err)
				}
				ai.RegisterOAuthProvider("myco", failingRefreshOAuthProvider{id: "myco"})
				t.Cleanup(func() { ai.UnregisterOAuthProvider("myco") })
				model, _, _, err := buildModel("myco/m1", testServices(t, dir))
				if err != nil {
					t.Fatal(err)
				}
				for _, want := range []string{"stored-key", "env-key"} {
					stream, err := model.Provider.Stream(t.Context(), ai.NormalizeContext(ai.Context{Messages: []ai.Message{ai.UserMessage{Content: ai.UserText("Hello")}}}), ai.StreamOptions{})
					if err != nil {
						t.Fatal(err)
					}
					for range stream.Events(t.Context()) {
					}
					if got := <-headers; got != want {
						t.Fatalf("request key = %q, want %q", got, want)
					}
					// Same credential deletion as /logout, without rebuilding the model.
					if err := auth.Delete(t.Context(), "myco"); err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
}

// These API kinds have no per-request key callback. Keep their shared builder's once-at-build resolution, including refresh errors, rather than silently dropping auth when startup stops pre-resolving it.
func TestBuildModelResolvesStaticAPIKeyOnce(t *testing.T) {
	for _, apiKind := range []ai.API{ai.APIGoogleGenerativeAI} {
		if pigstrip.Has(pigstrip.ListAPIs, string(apiKind)) {
			continue // this build compiles the API out: a model on it is not built (the strip tests of this package hold that answer)
		}
		t.Run(string(apiKind), func(t *testing.T) {
			dir := t.TempDir()
			config := `{"providers":{"static":{"baseUrl":"http://localhost:1","api":"` + string(apiKind) + `","models":[{"id":"m1"}]}}}`
			if err := os.WriteFile(filepath.Join(dir, "models.json"), []byte(config), 0o600); err != nil {
				t.Fatal(err)
			}
			auth, err := ai.NewAuthStorage(filepath.Join(dir, "auth.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err := auth.Set("static", ai.Credential{Type: ai.CredentialOAuth, Access: "old", Refresh: "stale", Expires: 1}); err != nil {
				t.Fatal(err)
			}
			calls := 0
			ai.RegisterOAuthProvider("static", failingRefreshOAuthProvider{id: "static", refresh: func(context.Context) (ai.OAuthCredentials, error) {
				calls++
				return ai.OAuthCredentials{}, io.ErrUnexpectedEOF
			}})
			t.Cleanup(func() { ai.UnregisterOAuthProvider("static") })
			_, _, _, err = buildModel("static/m1", testServices(t, dir))
			if err == nil || !strings.Contains(err.Error(), io.ErrUnexpectedEOF.Error()) || calls != 1 {
				t.Fatalf("build error = %v, refresh calls = %d; want one failed refresh", err, calls)
			}
			calls, keyCalls := 0, 0
			ai.RegisterOAuthProvider("static", failingRefreshOAuthProvider{id: "static", keyCalls: &keyCalls, refresh: func(context.Context) (ai.OAuthCredentials, error) {
				calls++
				return ai.OAuthCredentials{Access: "fresh", Refresh: "rotated", Expires: time.Now().Add(time.Hour).UnixMilli()}, nil
			}})
			_, _, _, err = buildModel("static/m1", testServices(t, dir))
			if err != nil || calls != 1 || keyCalls != 1 {
				t.Fatalf("build error = %v, refresh calls = %d, key derivations = %d; want one resolution", err, calls, keyCalls)
			}
		})
	}
}

// Pi 0.87.1 packages/ai/src/providers/radius.ts:36-38 owns OAuth per gateway. Startup must not send this credential through the global OAuth provider registry.
