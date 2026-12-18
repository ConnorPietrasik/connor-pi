package ai

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// pi: packages/ai/src/auth/oauth/{kimi-coding,xai,openai-chatgpt,openai-codex,openrouter,radius}.ts

// Pi's providers build a credential as an object literal, and auth.json keeps its member order: these providers write access before refresh
// (anthropic, github-copilot and meta write refresh first). Each builder carries its literal's order to the credential it persists.
func credentialMemberNames(t *testing.T, creds OAuthCredentials) []string {
	t.Helper()
	credential, err := credentialFromOAuth(creds)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(credential)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := authStorageObjectKeys(encoded)
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

func TestOAuthBuildersWriteCredentialMembersInPiOrder(t *testing.T) {
	token := func(name string, creds OAuthCredentials, err error, want ...string) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := credentialMemberNames(t, creds); !slices.Equal(got, want) {
			t.Errorf("%s members = %v, want %v", name, got, want)
		}
	}
	kimi, err := kimiCredentials(kimiTokenResponse{AccessToken: "a", RefreshToken: "r", ExpiresIn: 60})
	token("kimi-coding.ts:278", kimi, err, "type", "access", "refresh", "expires")

	refresh := "r"
	seconds := 60.0
	xai, err := xaiOAuthProvider{now: time.Now}.credentialsFromToken(xaiBody{AccessToken: "a", RefreshToken: &refresh, ExpiresIn: &seconds}, "")
	token("xai.ts:138", xai, err, "type", "access", "refresh", "expires")

	chatgpt, err := chatgptCredentialFromTokenResponse(chatgptTokenBody{
		"access_token": json.RawMessage(`"a"`), "refresh_token": json.RawMessage(`"r"`), "expires_in": json.RawMessage(`60`),
		"scope": json.RawMessage(`"` + chatgptDirectTokenScope + `"`),
	}, "client")
	token("openai-chatgpt.ts:174", chatgpt, err, "type", "access", "refresh", "expires", "clientId", "scopes")

	withOpenRouterToken(t, func(*http.Request) (*http.Response, error) { return cannedResp(200, `{"key":"sk-or"}`), nil })
	openrouter, err := exchangeOpenRouterCode(t.Context(), "c", "v")
	token("openrouter.ts:106", openrouter, err, "type", "access", "refresh", "expires")

	previous := http.DefaultClient
	http.DefaultClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		_, _ = io.Copy(io.Discard, r.Body)
		return cannedResp(200, `{"access_token":"a","refresh_token":"r","expires_in":60}`), nil
	})}
	t.Cleanup(func() { http.DefaultClient = previous })
	codex, err := postCodexTokenForm(t.Context(), formFields{{"grant_type", "refresh_token"}}, "refresh")
	token("openai-codex.ts:324", codex, err, "type", "access", "refresh", "expires")
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeRadiusJSON(w, 200, map[string]any{"access_token": "a", "refresh_token": "r", "expires_in": 3600, "scope": "gateway"})
	}))
	defer gateway.Close()
	radius, err := newTestRadiusOAuth(gateway.URL, time.Now()).requestOAuthToken(t.Context(), formFields{{"grant_type", "refresh_token"}})
	token("radius.ts:126", radius, err, "type", "access", "refresh", "expires", "scope")
	if !strings.Contains(strings.Join(codexCredentialMembers, ","), "accountId") {
		t.Errorf("the codex credential literal ends with accountId: %v", codexCredentialMembers)
	}
}

// pi: packages/ai/src/auth/oauth/{anthropic,meta,github-copilot}.ts
