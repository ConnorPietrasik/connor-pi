package coding

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/Pi-in-Go/PiG/ai"
)

// loginTestRuntime builds a ModelRuntime on an in-memory credential store and an optional models.json inside a temp agent dir. It never reads ~/.pig or a real auth.json.
func loginTestRuntime(t *testing.T, modelsJSON string) (*ModelRuntime, ai.CredentialStore) {
	t.Helper()
	// The ambient environment must not configure the providers under test.
	clearProviderEnvKeys(t)
	credentials := ai.NewInMemoryCredentialStore()
	modelsPath := new((*string)(nil))
	if modelsJSON != "" {
		path := filepath.Join(t.TempDir(), "models.json")
		if err := os.WriteFile(path, []byte(modelsJSON), 0o600); err != nil {
			t.Fatal(err)
		}
		modelsPath = new(&path)
	}
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("ANTHROPIC_OAUTH_TOKEN", "")
	t.Setenv("LOGIN_TEST_API_KEY", "")
	t.Setenv("PIG_CODING_AGENT_DIR", t.TempDir())
	runtime, err := CreateModelRuntime(t.Context(), CreateModelRuntimeOptions{Credentials: credentials, ModelsPath: modelsPath})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(runtime.Close)
	return runtime, credentials
}

func dummyKeyInteraction(key string) ai.AuthInteraction {
	return ai.AuthInteraction{Prompt: func(context.Context, ai.AuthPrompt) (string, error) { return key, nil }, Notify: func(ai.AuthEvent) {}}
}

// models.ts:767-774 rejects an unknown provider ID with ModelsError("provider") and a method the provider lacks with ModelsError("auth"), both before any prompt.
func TestModelRuntimeLoginRejectsUnknownProviderAndUnsupportedMethod(t *testing.T) {
	runtime, credentials := loginTestRuntime(t, "")
	prompted := false
	interaction := ai.AuthInteraction{Prompt: func(context.Context, ai.AuthPrompt) (string, error) { prompted = true; return "key", nil }}
	var modelsErr *ai.ModelsError
	_, err := runtime.Login(t.Context(), "no-such-provider", ai.CredentialAPIKey, interaction)
	if !errors.As(err, &modelsErr) || modelsErr.Code != ai.ModelsErrorProvider || modelsErr.Message != "Unknown provider: no-such-provider" {
		t.Fatalf("unknown provider error = %#v", err)
	}
	// A known provider whose auth has no api_key method was openai-codex, the only one this build had.
	// Every provider left offers api_key, so there is no unsupported-method case to assert here.
	if prompted {
		t.Fatal("login prompted before method validation")
	}
	if saved, err := credentials.Read(t.Context(), "no-such-provider"); err != nil || saved != nil {
		t.Fatalf("credential stored for unknown provider = %+v, %v", saved, err)
	}
}

// An API-key login runs the provider's login once, with the caller's interaction.
func TestModelRuntimeLoginRunsAPIKeyLogin(t *testing.T) {
	runtime, _ := loginTestRuntime(t, "")
	calls := 0
	provider := nativeCompatProvider(nativeCompatModel("key-model", "login-key", "https://key.invalid/v1"))
	provider.Auth.APIKey = &ai.APIKeyAuth{Name: "Login API key", Login: func(_ context.Context, _ ai.AuthInteraction) (ai.Credential, error) {
		calls++
		return ai.Credential{Type: ai.CredentialAPIKey, Key: "access"}, nil
	}}
	if err := runtime.RegisterNativeProvider(provider); err != nil {
		t.Fatal(err)
	}
	credential, err := runtime.Login(t.Context(), provider.ID, ai.CredentialAPIKey, ai.AuthInteraction{})
	if err != nil {
		t.Fatal(err)
	}
	if credential.Key != "access" || calls != 1 {
		t.Fatalf("login = %+v calls=%d", credential, calls)
	}
}

// model-runtime.ts:817-829 serializes same-provider credential operations through enqueueCredentialOperation. A second login on a models.json provider starts only after the first one finishes.
func TestModelRuntimeLoginSerializesComposedProvider(t *testing.T) {
	const modelsJSON = `{"providers":{"login-custom":{"baseUrl":"https://custom.invalid/v1","apiKey":"$LOGIN_TEST_API_KEY","api":"openai-completions","models":[{"id":"custom-model"}]}}}`
	for _, id := range []string{"login-custom"} {
		t.Run(id, func(t *testing.T) { testModelRuntimeLoginSerializes(t, id, modelsJSON) })
	}
}

func testModelRuntimeLoginSerializes(t *testing.T, id, modelsJSON string) {
	synctest.Test(t, func(t *testing.T) {
		runtime, _ := loginTestRuntime(t, modelsJSON)
		var mu sync.Mutex
		var order []string
		release := make(chan struct{})
		prompt := func(name string, block bool) ai.AuthInteraction {
			return ai.AuthInteraction{Prompt: func(ctx context.Context, _ ai.AuthPrompt) (string, error) {
				mu.Lock()
				order = append(order, name+":start")
				mu.Unlock()
				if block {
					select {
					case <-release:
					case <-ctx.Done():
						return "", context.Cause(ctx)
					}
				}
				mu.Lock()
				order = append(order, name+":end")
				mu.Unlock()
				return name, nil
			}}
		}
		var wg sync.WaitGroup
		errs := make([]error, 2)
		wg.Go(func() {
			_, errs[0] = runtime.Login(t.Context(), id, ai.CredentialAPIKey, prompt("first", true))
		})
		synctest.Wait()
		wg.Go(func() {
			_, errs[1] = runtime.Login(t.Context(), id, ai.CredentialAPIKey, prompt("second", false))
		})
		// Every goroutine is durably blocked here, so a second login that is not queued behind the first has already prompted.
		synctest.Wait()
		mu.Lock()
		snapshot := strings.Join(order, ",")
		mu.Unlock()
		if snapshot != "first:start" {
			t.Fatalf("order while the first login prompts = %s, want first:start", snapshot)
		}
		close(release)
		wg.Wait()
		if errs[0] != nil || errs[1] != nil {
			t.Fatalf("errors = %v, %v", errs[0], errs[1])
		}
		want := []string{"first:start", "first:end", "second:start", "second:end"}
		mu.Lock()
		defer mu.Unlock()
		if strings.Join(order, ",") != strings.Join(want, ",") {
			t.Fatalf("order = %v, want %v", order, want)
		}
	})
}
