package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// failingRefreshOAuthProvider rejects refresh by default and allows tests to control refresh completion and count auth derivations.
type failingRefreshOAuthProvider struct {
	id       string
	refresh  func(context.Context) (ai.OAuthCredentials, error)
	keyCalls *int
}

func (p failingRefreshOAuthProvider) ID() string               { return p.id }
func (p failingRefreshOAuthProvider) Name() string             { return p.id }
func (p failingRefreshOAuthProvider) UsesCallbackServer() bool { return false }
func (p failingRefreshOAuthProvider) Login(ai.OAuthLoginCallbacks) (ai.OAuthCredentials, error) {
	return ai.OAuthCredentials{}, errors.New("login not supported in test")
}
func (p failingRefreshOAuthProvider) RefreshToken(ai.OAuthCredentials) (ai.OAuthCredentials, error) {
	return ai.OAuthCredentials{}, errors.New("token refresh request failed")
}
func (p failingRefreshOAuthProvider) RefreshTokenContext(ctx context.Context, credentials ai.OAuthCredentials) (ai.OAuthCredentials, error) {
	if p.refresh != nil {
		return p.refresh(ctx)
	}
	if err := ctx.Err(); err != nil {
		return ai.OAuthCredentials{}, err
	}
	return p.RefreshToken(credentials)
}
func (p failingRefreshOAuthProvider) GetAPIKey(creds ai.OAuthCredentials) string {
	if p.keyCalls != nil {
		(*p.keyCalls)++
	}
	return creds.Access
}
func (p failingRefreshOAuthProvider) OAuthCredentialStatus() (ai.OAuthCredentialStatus, bool) {
	return ai.OAuthCredentialStatus{}, false
}
func (p failingRefreshOAuthProvider) StoreOAuthCredentials(ai.OAuthCredentials) (string, error) {
	return "", errors.New("store not supported in test")
}
func (p failingRefreshOAuthProvider) DeleteOAuthCredentials() (bool, error) { return false, nil }

// Pi 0.87.1 packages/coding-agent/src/core/model-resolver.ts:419 selects a model without resolving auth. packages/ai/src/models.ts:657 and auth/resolve.ts:87 resolve stored OAuth on the request and propagate refresh failures.
func TestBuildModel_OAuthRefreshFailureSurfacesWhenNoFallback(t *testing.T) {
	for _, tc := range []struct {
		name     string
		provider string
		spec     string
		envKey   string
	}{
		{"openai-completions", "openai", "openai/gpt-4o-mini", "OPENAI_API_KEY"},
		{"openai-responses", "openai", "openai/gpt-5.5", "OPENAI_API_KEY"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			agentDirForModelOverride = dir
			t.Cleanup(func() { agentDirForModelOverride = "" })
			// Guarantee no env-key fallback masks the refresh failure.
			t.Setenv(tc.envKey, "")
			if tc.name == "openai-completions" {
				config := `{"providers":{"openai":{"models":[{"id":"gpt-4o-mini","api":"openai-completions"}]}}}`
				if err := os.WriteFile(filepath.Join(dir, "models.json"), []byte(config), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			auth, err := ai.NewAuthStorage(filepath.Join(dir, "auth.json"))
			if err != nil {
				t.Fatalf("NewAuthStorage: %v", err)
			}
			if err := auth.Set(tc.provider, ai.Credential{
				Type:    ai.CredentialOAuth,
				Refresh: "stale-refresh",
				Access:  "stale-access",
				Expires: time.Now().UnixMilli() - 60_000, // expired → forces refresh
			}); err != nil {
				t.Fatalf("auth.Set: %v", err)
			}

			ai.RegisterOAuthProvider(tc.provider, failingRefreshOAuthProvider{id: tc.provider})
			t.Cleanup(func() { ai.UnregisterOAuthProvider(tc.provider) })

			model, _, _, err := buildModel(tc.spec, testServices(t, dir))
			if err != nil {
				t.Fatalf("buildModel(%q) resolved OAuth before a request: %v", tc.spec, err)
			}
			if _, err = model.Provider.Stream(t.Context(), ai.NormalizeContext(ai.Context{Messages: []ai.Message{ai.UserMessage{Content: ai.UserText("Hello")}}}), ai.StreamOptions{}); err == nil || !strings.Contains(err.Error(), "token refresh request failed") {
				t.Fatalf("first request error = %v, want stored credential refresh failure", err)
			}
		})
	}
}

// A stored credential owns the provider in upstream resolveProviderAuth, so a
// failed refresh must surface even when ambient auth is configured. Falling
// back would silently switch identities after a credential failure.
func TestBuildModel_StoredOAuthRefreshFailureBlocksEnvFallback(t *testing.T) {
	dir := t.TempDir()
	agentDirForModelOverride = dir
	t.Cleanup(func() { agentDirForModelOverride = "" })
	t.Setenv("OPENAI_API_KEY", "sk-env-fallback")

	auth, err := ai.NewAuthStorage(filepath.Join(dir, "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStorage: %v", err)
	}
	if err := auth.Set("openai", ai.Credential{
		Type:    ai.CredentialOAuth,
		Refresh: "stale-refresh",
		Access:  "stale-access",
		Expires: time.Now().UnixMilli() - 60_000,
	}); err != nil {
		t.Fatalf("auth.Set: %v", err)
	}
	ai.RegisterOAuthProvider("openai", failingRefreshOAuthProvider{id: "openai"})
	t.Cleanup(func() { ai.UnregisterOAuthProvider("openai") })

	model, _, _, err := buildModel("openai/gpt-4o-mini", testServices(t, dir))
	if err != nil {
		t.Fatalf("buildModel resolved OAuth before a request: %v", err)
	}
	if _, err := model.Provider.Stream(t.Context(), ai.NormalizeContext(ai.Context{Messages: []ai.Message{ai.UserMessage{Content: ai.UserText("Hello")}}}), ai.StreamOptions{}); err == nil || !strings.Contains(err.Error(), "token refresh request failed") {
		t.Fatalf("first request error = %v, want stored credential refresh failure, not env fallback", err)
	}
}

func TestBuildModelContextCancelsOAuthRefresh(t *testing.T) {
	dir := t.TempDir()
	agentDirForModelOverride = dir
	t.Cleanup(func() { agentDirForModelOverride = "" })
	t.Setenv("OPENAI_API_KEY", "")
	auth, err := ai.NewAuthStorage(filepath.Join(dir, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.Set("openai", ai.Credential{Type: ai.CredentialOAuth, Refresh: "stale", Access: "old", Expires: 1}); err != nil {
		t.Fatal(err)
	}
	started := make(chan context.Context, 1)
	ai.RegisterOAuthProvider("openai", failingRefreshOAuthProvider{
		id: "openai",
		refresh: func(ctx context.Context) (ai.OAuthCredentials, error) {
			started <- ctx
			<-ctx.Done()
			return ai.OAuthCredentials{}, ctx.Err()
		},
	})
	t.Cleanup(func() { ai.UnregisterOAuthProvider("openai") })
	// Startup's lifetime must not be captured by the per-request callback.
	buildCtx, cancelBuild := context.WithCancel(t.Context())
	cancelBuild()
	model, _, _, err := buildModelContext(buildCtx, "openai/gpt-4o-mini", testServices(t, dir))
	if err != nil {
		t.Fatalf("buildModelContext resolved OAuth before a request: %v", err)
	}
	type requestContextKey struct{}
	requestMarker := new(17)
	ctx, cancel := context.WithCancel(context.WithValue(t.Context(), requestContextKey{}, requestMarker))
	defer cancel()
	type streamOutcome struct {
		stream *ai.AssistantMessageEventStream
		err    error
	}
	result := make(chan streamOutcome, 1)
	go func() {
		stream, streamErr := model.Provider.Stream(ctx, ai.NormalizeContext(ai.Context{Messages: []ai.Message{ai.UserMessage{Content: ai.UserText("Hello")}}}), ai.StreamOptions{})
		result <- streamOutcome{stream, streamErr}
	}()
	select {
	case refreshCtx := <-started:
		// Pi hands the refresh AbortSignal.any([signal, AbortSignal.timeout(15_000)]) (resolve.ts:149-153): the request's values, a 15 s deadline, and the request's cancellation, which the cancel below proves.
		if refreshCtx.Value(requestContextKey{}) != requestMarker {
			t.Error("refresh did not receive the request's values")
		}
		if deadline, ok := refreshCtx.Deadline(); !ok || time.Until(deadline) > 15*time.Second || time.Until(deadline) < 10*time.Second {
			t.Errorf("refresh deadline = %v, %v; want about 15 s", deadline, ok)
		}
	case <-time.After(testbudget.Wait(t)):
		t.Fatal("request did not start OAuth refresh")
	}
	cancel()
	completed := <-result
	if completed.err == nil || !strings.Contains(completed.err.Error(), "This operation was aborted") {
		t.Fatalf("request error = %v, want cancellation", completed.err)
	}
	stored, ok, err := auth.GetRaw("openai")
	if err != nil || !ok || stored.Access != "old" || stored.Refresh != "stale" {
		t.Fatalf("stored credential = %#v, ok=%v, err=%v; cancellation must not write", stored, ok, err)
	}
}
