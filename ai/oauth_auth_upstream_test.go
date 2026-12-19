package ai

// pi: packages/ai/src/oauth.ts

import (
	"reflect"
	"testing"
)

// Ports packages/ai/test/oauth-auth.test.ts:21,30,37,42,47,53,58,64,83,101,130,148.
func TestOAuthAuthAdaptersUpstream(t *testing.T) {
	// This fork ships an OAuth flow for openai-codex and openrouter; the rest of upstream's list is cut.
	t.Run("identifies only subscription-backed OAuth flows as subscriptions", func(t *testing.T) {
		for _, id := range []string{"openai-codex", "openrouter"} {
			method, ok := OAuthProviderAuth(id)
			if !ok || method.IsSubscription != (id != "openrouter") {
				t.Errorf("%s method=%+v present=%v", id, method, ok)
			}
			if got := IsOAuthSubscriptionProvider(id); got != (id != "openrouter") {
				t.Errorf("%s IsOAuthSubscriptionProvider=%v", id, got)
			}
		}
	})
	for _, id := range []string{"openai-codex", "openrouter"} {
		t.Run(id+" toAuth derives the api key from the access token", func(t *testing.T) {
			method, ok := OAuthProviderAuth(id)
			if !ok {
				t.Fatal("missing OAuth method")
			}
			cred := Credential{Type: CredentialOAuth, Access: "token", Refresh: "r"}
			if id == "openrouter" {
				cred.Refresh = ""
				cred.Expires = 9007199254740991
			}
			auth, err := method.ToAuth(cred)
			if err != nil || !reflect.DeepEqual(auth, ModelAuth{APIKey: "token"}) {
				t.Fatalf("auth=%#v %v", auth, err)
			}
			if id == "openrouter" {
				fresh, err := method.Refresh(t.Context(), cred)
				if err != nil || !reflect.DeepEqual(fresh, cred) {
					t.Fatalf("refresh=%#v %v", fresh, err)
				}
			}
		})
	}
}
