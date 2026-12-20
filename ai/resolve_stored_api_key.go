package ai

import (
	"context"
	"errors"
)

// ResolveStoredAPIKeyFromStorageContext returns the stored API key for
// providerID, or ok=false when the store holds no API-key credential for it.
// A stored OAuth credential has no handler any more and reports ok=false.
func ResolveStoredAPIKeyFromStorageContext(ctx context.Context, storage *AuthStorage, providerID string) (string, bool, error) {
	if storage == nil {
		return "", false, errors.New("nil auth storage")
	}
	credential, ok, err := storage.GetRaw(providerID)
	if err != nil || !ok {
		return "", ok, err
	}
	if credential.Type != CredentialAPIKey {
		return "", false, nil
	}
	return credential.Key, true, nil
}
