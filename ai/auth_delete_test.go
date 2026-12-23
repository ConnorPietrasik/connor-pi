package ai

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Pi auth-storage.ts:477-486 commits deletion under the cancellable storage lock.
func TestAuthStorageDeleteCancellationPreservesCredential(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	store, err := NewAuthStorage(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Set("provider", Credential{Type: CredentialAPIKey, Key: "stored"}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	cause := errors.New("cancel deletion after acquiring lock")
	read := readAuthFile
	readAuthFile = func(name string) ([]byte, error) {
		data, err := read(name)
		cancel(cause)
		return data, err
	}
	t.Cleanup(func() { readAuthFile = read })
	credentials := NewRuntimeCredentials(store)
	credentials.SetRuntimeAPIKey("provider", "runtime")
	if err := credentials.Delete(ctx, "provider"); !errors.Is(err, cause) {
		t.Fatalf("Delete = %v; want cancellation cause", err)
	}
	if !credentials.HasRuntimeAPIKey("provider") {
		t.Fatal("cancelled deletion cleared runtime key")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(after, before) {
		t.Fatalf("cancelled deletion changed file: %s, %v", after, err)
	}
	if _, err := os.Stat(path + ".lock"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deletion retained file lock: %v", err)
	}
}

