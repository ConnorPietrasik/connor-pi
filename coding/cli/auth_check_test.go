package cli

// pi: packages/coding-agent/src/cli/auth-check.ts

// Ports upstream packages/coding-agent/test/auth-check.test.ts.

import (
	"context"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"reflect"
	"testing"
)

// isolateAuthEnv clears the ambient credentials the built-in providers read so
// a developer's environment cannot satisfy a check.
func isolateAuthEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{"OPENAI_API_KEY", "KIMI_API_KEY", "ANTHROPIC_API_KEY", "ANTHROPIC_OAUTH_TOKEN", "ANTHROPIC_AUTH_TOKEN", "COPILOT_GITHUB_TOKEN", "MISSING_AUTH_CHECK_KEY"} {
		t.Setenv(name, "")
	}
}

func createAuthTestRuntime(t *testing.T, credentials ai.CredentialStore, refreshOnCreate bool) *codingagent.RequestAuthRuntime {
	t.Helper()
	runtime, err := codingagent.NewRequestAuthRuntime(context.Background(), codingagent.RequestAuthRuntimeOptions{
		Credentials:     credentials,
		RefreshOnCreate: refreshOnCreate,
	})
	if err != nil {
		t.Fatal(err)
	}
	return runtime
}

func checkAuthArgs(t *testing.T, runtime *codingagent.RequestAuthRuntime, refresh bool, args ...string) AuthCheckResult {
	t.Helper()
	result, err := CheckProviderAuth(context.Background(), parseArgs(args), args, runtime, refresh)
	if err != nil {
		t.Fatalf("CheckProviderAuth(%v) error: %v", args, err)
	}
	return result
}

func replaceOAuthRefresh(t *testing.T, runtime *codingagent.RequestAuthRuntime, providerID string, refresh func(context.Context, ai.Credential) (ai.Credential, error)) {
	t.Helper()
	provider := runtime.GetProvider(providerID)
	if provider == nil || provider.Auth.OAuth == nil {
		t.Fatalf("%s OAuth provider is not registered", providerID)
	}
	provider.Auth.OAuth.Refresh = refresh
}

func TestAuthCheckReportsUnknownProviderAsNotReady(t *testing.T) {
	isolateAuthEnv(t)
	runtime := createAuthTestRuntime(t, ai.NewInMemoryAuthStorage(nil), false)
	got := checkAuthArgs(t, runtime, false, "--provider", "not-installed")
	want := AuthCheckResult{Status: AuthCheckNotReady, Provider: "not-installed", Reason: AuthCheckProviderNotFound}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestAuthCheckAcceptsJSONCredentialsAndNoRefresh(t *testing.T) {
	got, err := ParseAuthCommand([]string{"auth", "check", "--provider", "openai"})
	if err != nil {
		t.Fatal(err)
	}
	want := &AuthCommand{Kind: AuthCommandCheck, Args: []string{"--provider", "openai"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	got, err = ParseAuthCommand([]string{"auth", "check", "--json", "--credentials", "--no-refresh", "--provider", "openai"})
	if err != nil {
		t.Fatal(err)
	}
	want = &AuthCommand{Kind: AuthCommandCheck, Args: []string{"--provider", "openai"}, JSON: true, Credentials: true, NoRefresh: true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
