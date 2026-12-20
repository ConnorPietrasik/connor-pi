package ai

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

// The integration's open credential union and this lane's typed account field must survive the same refresh/store conversion.
func TestIntakeOAuthAccountAndProviderFieldsShareCredentialRoundTrip(t *testing.T) {
	var original Credential
	if err := json.Unmarshal([]byte(`{"type":"oauth","refresh":"refresh","access":"old","expires":1,"accountId":"acct-typed","scope":"scope-typed","availableModelIds":["model-one"],"providerOwned":{"tenant":"tenant-one"}}`), &original); err != nil {
		t.Fatal(err)
	}
	oauth := credentialToOAuth(original)
	if oauth.AccountID != "acct-typed" || oauth.Scope != "scope-typed" || string(oauth.Extra["providerOwned"]) != `{"tenant":"tenant-one"}` {
		t.Fatalf("OAuth=%#v", oauth)
	}
	oauth.Access = "refreshed"
	refreshed, err := credentialFromOAuth(oauth)
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewAuthStorage(filepath.Join(t.TempDir(), "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Set("custom", refreshed); err != nil {
		t.Fatal(err)
	}
	stored, err := store.Read(t.Context(), "custom")
	if err != nil {
		t.Fatal(err)
	}
	if stored.AccountID != "acct-typed" || stored.Access != "refreshed" || stored.Scope != "scope-typed" {
		t.Fatalf("stored=%#v", stored)
	}
	assertShapeJSON(t, stored.AvailableModelIDs, `["model-one"]`)
	assertShapeJSON(t, stored.Extra["providerOwned"], `{"tenant":"tenant-one"}`)
}
