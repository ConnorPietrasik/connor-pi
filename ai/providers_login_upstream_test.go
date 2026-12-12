package ai

import (
	"context"
	"reflect"
	"testing"
)

func loginWithAnswers(t *testing.T, auth *APIKeyAuth, answers []string) (Credential, []AuthEvent) {
	t.Helper()
	if auth.Login == nil {
		t.Fatal("provider-owned login is missing")
	}
	events := []AuthEvent{}
	credential, err := auth.Login(t.Context(), AuthInteraction{Prompt: func(_ context.Context, prompt AuthPrompt) (string, error) {
		if len(answers) == 0 {
			t.Fatalf("unexpected %s prompt", prompt.Type())
		}
		answer := answers[0]
		answers = answers[1:]
		return answer, nil
	}, Notify: func(event AuthEvent) { events = append(events, event) }})
	if err != nil {
		t.Fatal(err)
	}
	if len(answers) != 0 {
		t.Fatal("not all prompts were awaited")
	}
	return credential, events
}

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
