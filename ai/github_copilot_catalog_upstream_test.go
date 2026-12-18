package ai

// pi: packages/ai/src/auth/oauth/github-copilot.ts
// pi: packages/ai/src/providers/github-copilot.ts

import (
	"net/http"
	"strings"
	"testing"
)

// .upstream/v0.87.1/packages/ai/test/github-copilot-oauth.test.ts:232
func TestCopilotRefreshDoesNotRetryCatalogThrottlingUpstream(t *testing.T) {
	calls := 0
	previous := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = previous })
	http.DefaultClient = &http.Client{Transport: metaRoundTripper(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Path, "/copilot_internal/v2/token") {
			return metaJSONResponse(200, map[string]any{"token": copilotUpstreamAccess, "expires_at": 9999999999}), nil
		}
		if r.URL.String() != copilotUpstreamModelsURL {
			t.Errorf("unexpected URL %s", r.URL)
		}
		calls++
		response := metaJSONResponse(429, map[string]any{"error": "too many requests"})
		response.Status = "429"
		response.Header.Set("Retry-After", "0")
		return response, nil
	})}
	method, ok := OAuthProviderAuth("github-copilot")
	if !ok {
		t.Fatal("missing Copilot")
	}
	_, err := method.Refresh(t.Context(), Credential{Type: CredentialOAuth, Access: "old-access-token", Refresh: "ghu_refresh_token"})
	if err == nil || !strings.Contains(err.Error(), "429") || calls != 1 {
		t.Fatalf("refresh=%v calls=%d", err, calls)
	}
}
