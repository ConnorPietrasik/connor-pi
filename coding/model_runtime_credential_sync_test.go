package coding

import (
	"context"
	"errors"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)


// model-runtime.ts:613-631 setRuntimeApiKey and removeRuntimeApiKey queue behind the provider's other credential operations, change the runtime credential, then synchronize local state. A synchronization failure is a CredentialSynchronizationError that names the operation and carries the credential (an api_key for set, none for remove) while the runtime change stays committed.
func TestModelRuntimeRuntimeAPIKeyOperationsReportSynchronizationFailure(t *testing.T) {
	services, _ := nativeCompatServices(t, "", nil)
	provider := nativeCompatProvider(nativeCompatModel("one", "runtimekey", "https://custom.invalid/v1"))
	cause := errors.New("cached catalog unavailable")
	provider.RefreshModels = func(ai.RefreshModelsContext) error { return cause }
	runtime := services.ModelRuntime()
	if err := runtime.RegisterNativeProvider(provider); err != nil {
		t.Fatal(err)
	}
	err := runtime.SetRuntimeApiKey(t.Context(), provider.ID, "sk-runtime")
	committed, ok := errors.AsType[*CredentialSynchronizationError](err)
	if !ok || committed.Operation != CredentialSynchronizationSetRuntimeAPIKey || committed.ProviderID != provider.ID || committed.Credential == nil || committed.Credential.Type != ai.CredentialAPIKey || committed.Credential.Key != "sk-runtime" || !errors.Is(err, cause) {
		t.Fatalf("set error = %#v", err)
	}
	if key, ok := services.Registry().RuntimeAPIKey(provider.ID); !ok || key != "sk-runtime" {
		t.Fatalf("runtime key after a failed synchronization = %q, %v; the change stays committed", key, ok)
	}
	err = runtime.RemoveRuntimeApiKey(t.Context(), provider.ID)
	committed, ok = errors.AsType[*CredentialSynchronizationError](err)
	if !ok || committed.Operation != CredentialSynchronizationRemoveRuntimeAPIKey || committed.Credential != nil || !errors.Is(err, cause) {
		t.Fatalf("remove error = %#v", err)
	}
	if _, ok := services.Registry().RuntimeAPIKey(provider.ID); ok {
		t.Fatal("the runtime key must be removed")
	}
}

// An operation whose context already ended returns its cause before it changes anything (operationSignal, enqueueCredentialOperation).
func TestModelRuntimeRuntimeAPIKeyOperationHonorsACancelledContext(t *testing.T) {
	services, _ := nativeCompatServices(t, "", nil)
	provider := nativeCompatProvider(nativeCompatModel("one", "runtimekey", "https://custom.invalid/v1"))
	runtime := services.ModelRuntime()
	if err := runtime.RegisterNativeProvider(provider); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancelCause(t.Context())
	stop := errors.New("stop")
	cancel(stop)
	if err := runtime.SetRuntimeApiKey(ctx, provider.ID, "sk-never"); !errors.Is(err, stop) {
		t.Fatalf("SetRuntimeAPIKey on a cancelled context = %v, want the cancel cause", err)
	}
	if _, ok := services.Registry().RuntimeAPIKey(provider.ID); ok {
		t.Fatal("a cancelled operation must not set the key")
	}
}
