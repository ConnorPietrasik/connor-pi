package ai

import (
	"errors"
	"path/filepath"
	"testing"
)

type accountMetadataOAuthProvider struct{ fakeOAuthProvider }

func (accountMetadataOAuthProvider) ID() string { return "account-metadata-test" }
func (accountMetadataOAuthProvider) RefreshToken(credentials OAuthCredentials) (OAuthCredentials, error) {
	if credentials.AccountID != "account-old" || credentials.Scope != "scope-retained" {
		return OAuthCredentials{}, errors.New("input credential metadata lost")
	}
	credentials.AccountID = "account-new"
	return credentials, nil
}

func TestOAuthAccountMetadataPersistsAcrossRefresh(t *testing.T) {
	provider := accountMetadataOAuthProvider{}
	RegisterOAuthProvider(provider.ID(), provider)
	t.Cleanup(func() { UnregisterOAuthProvider(provider.ID()) })
	storage, err := NewAuthStorage(filepath.Join(t.TempDir(), "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	initial := Credential{Type: CredentialOAuth, Access: "access", Refresh: "refresh", Expires: 0, AccountID: "account-old", Scope: "scope-retained"}
	if err = storage.Set(provider.ID(), initial); err != nil {
		t.Fatal(err)
	}
	key, ok, err := ResolveStoredAPIKeyFromStorageContext(t.Context(), storage, provider.ID())
	if err != nil || !ok || key != "access" {
		t.Fatalf("key=%q ok=%v err=%v", key, ok, err)
	}
	persisted, ok, err := storage.Get(provider.ID())
	if err != nil || !ok || persisted.AccountID != "account-new" || persisted.Scope != "scope-retained" {
		t.Fatalf("persisted=%#v ok=%v err=%v", persisted, ok, err)
	}
	refreshed, err := oauthRefresh(provider)(t.Context(), initial)
	if err != nil || refreshed.AccountID != "account-new" || refreshed.Scope != "scope-retained" {
		t.Fatalf("auth refresh=%#v err=%v", refreshed, err)
	}
}
