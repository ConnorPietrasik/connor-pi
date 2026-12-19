package ai

import (
	"context"
	"reflect"
	"testing"
)

// .upstream/v0.87.1/packages/ai/test/providers.test.ts:474
func TestEnvAPIKeyAuthLoginUpstream(t *testing.T) {
	auth := EnvAPIKeyAuth("Test key", "TEST_KEY")
	if auth.Login == nil {
		t.Fatal("login is missing")
	}
	credential, err := auth.Login(t.Context(), AuthInteraction{Prompt: func(_ context.Context, prompt AuthPrompt) (string, error) {
		if prompt.Type() != "secret" {
			t.Fatal("prompt is not secret")
		}
		return "entered-key", nil
	}, Notify: func(AuthEvent) {}})
	if err != nil || !reflect.DeepEqual(credential, Credential{Type: CredentialAPIKey, Key: "entered-key"}) {
		t.Fatalf("credential=%#v error=%v", credential, err)
	}
}
