package codingagent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

const brokenCustomProvider = `{"providers":{"%s":{"api":"openai-completions","apiKey":"x","models":[{"id":"m1"}]}}}`

func syncRuntime(t *testing.T, dir, providerID string, credentials ai.CredentialStore) *RequestAuthRuntime {
	t.Helper()
	body := strings.Replace(brokenCustomProvider, "%s", providerID, 1)
	if err := os.WriteFile(filepath.Join(dir, "models.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	runtime, err := NewRequestAuthRuntime(t.Context(), RequestAuthRuntimeOptions{Credentials: credentials, AgentDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	return runtime
}

// model-runtime.ts:591-611 synchronizeCredentialState: recomposing the provider
// after its credential changed throws CredentialSynchronizationError when its
// models.json composition fails; the message names the operation and provider.
func TestSynchronizeCredentialStateReportsCompositionFailure(t *testing.T) {
	dir := t.TempDir()
	runtime := syncRuntime(t, dir, "myprov", ai.NewInMemoryAuthStorage(nil))
	for _, op := range []CredentialSynchronizationOperation{CredentialSynchronizationSetRuntimeAPIKey, CredentialSynchronizationRemoveRuntimeAPIKey} {
		err := runtime.SynchronizeCredentialState(t.Context(), "myprov", op, nil)
		syncErr, ok := errors.AsType[*CredentialSynchronizationError](err)
		if !ok || syncErr.ProviderID != "myprov" || syncErr.Operation != op {
			t.Fatalf("%s: err = %v", op, err)
		}
		want := "Credential " + string(op) + " committed for myprov, but local synchronization failed"
		if err.Error() != want || !strings.Contains(syncErr.Cause.Error(), `"baseUrl" is required when defining custom models`) {
			t.Fatalf("%s: message %q cause %v", op, err, syncErr.Cause)
		}
	}
	if err := runtime.SynchronizeCredentialState(t.Context(), "anthropic", CredentialSynchronizationSetRuntimeAPIKey, nil); err != nil {
		t.Fatalf("a built-in provider without a models.json entry failed to synchronize: %v", err)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if err := runtime.SynchronizeCredentialState(cancelled, "anthropic", CredentialSynchronizationSetRuntimeAPIKey, nil); err == nil {
		t.Fatal("a cancelled synchronization succeeded")
	}
}


// failingReadStore fails Read for one provider, as a stored credential whose value cannot be resolved does.
type failingReadStore struct {
	ai.CredentialStore
	failing string
}

func (s failingReadStore) Read(ctx context.Context, providerID string) (*ai.Credential, error) {
	if providerID == s.failing {
		return nil, errors.New("credential unreadable")
	}
	return s.CredentialStore.Read(ctx, providerID)
}

// model-runtime.ts:380-431 refreshProviderAvailability reads only the changed provider: another provider's unreadable
// credential does not fail its synchronization, and its own does.
func TestSynchronizeCredentialStateChecksOnlyTheChangedProvider(t *testing.T) {
	store := failingReadStore{CredentialStore: ai.NewInMemoryAuthStorage(nil), failing: "openai"}
	runtime := syncRuntime(t, t.TempDir(), "myprov", store)
	if err := runtime.SynchronizeCredentialState(t.Context(), "anthropic", CredentialSynchronizationRemoveRuntimeAPIKey, nil); err != nil {
		t.Fatalf("an unrelated provider's credential failed anthropic's synchronization: %v", err)
	}
	err := runtime.SynchronizeCredentialState(t.Context(), "openai", CredentialSynchronizationSetRuntimeAPIKey, nil)
	if syncErr, ok := errors.AsType[*CredentialSynchronizationError](err); !ok || syncErr.Cause.Error() != "credential unreadable" {
		t.Fatalf("openai synchronization = %v", err)
	}
	if !strings.Contains(runtime.GetError(), "Availability refresh: credential unreadable") {
		t.Fatalf("availability error = %q", runtime.GetError())
	}
	if err := runtime.SynchronizeCredentialState(t.Context(), "anthropic", CredentialSynchronizationSetRuntimeAPIKey, nil); err != nil || strings.Contains(runtime.GetError(), "Availability refresh") {
		t.Fatalf("a later success kept the availability error: %v, %q", err, runtime.GetError())
	}
}

// Synchronization runs on the owner loop while the Anthropic subscription warning checks auth off the loop
// (maybeWarnAboutAnthropicSubscriptionAuthAsync); it must not rewrite the provider maps that check reads. Run with -race.
func TestSynchronizeCredentialStateLeavesProvidersForConcurrentAuthChecks(t *testing.T) {
	runtime := syncRuntime(t, t.TempDir(), "myprov", ai.NewInMemoryAuthStorage(nil))
	var wg sync.WaitGroup
	stop := make(chan struct{})
	wg.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
				_, _ = runtime.CheckAuth(t.Context(), "anthropic")
			}
		}
	})
	for range 50 {
		_ = runtime.SynchronizeCredentialState(t.Context(), "anthropic", CredentialSynchronizationSetRuntimeAPIKey, nil)
		_ = runtime.SynchronizeCredentialState(t.Context(), "myprov", CredentialSynchronizationRemoveRuntimeAPIKey, nil)
	}
	close(stop)
	wg.Wait()
}


