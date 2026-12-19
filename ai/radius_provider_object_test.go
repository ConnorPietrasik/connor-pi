package ai

import (
	"context"
	"net/http"
	"testing"
)

func setRadiusKey(store *InMemoryCredentialStore) error {
	_, err := store.Modify(context.Background(), "radius", func(*Credential) (*Credential, error) {
		return &Credential{Type: CredentialAPIKey, Key: "radius-key"}, nil
	})
	return err
}

// radius.ts:44: a stored catalog restores only the models whose provider is this provider's id.
func TestRadiusProviderObjectRestoresOnlyItsOwnStoredModels(t *testing.T) {
	routeRadiusGateway(t, func(http.ResponseWriter, *http.Request) { t.Error("offline refresh contacted the gateway") })
	own := GetRadiusModelsFromConfig("radius", radiusTestGatewayConfig(t))
	foreign := GetRadiusModelsFromConfig("other", radiusTestGatewayConfig(t))
	stored := radiusStoreEntry(append(foreign[:1:1], own[1]))
	var value any = NewRadiusProvider(RadiusProviderOptions{})
	provider, ok := value.(*ModelsProvider)
	if !ok {
		t.Fatalf("NewRadiusProvider returns %T", value)
	}
	published := false
	err := provider.RefreshModels(RefreshModelsContext{Stored: stored, Signal: context.Background(), Publish: func(publication ModelsPublication) (bool, error) {
		publication.Update()
		published = true
		return true, nil
	}})
	if err != nil || !published {
		t.Fatalf("refresh = %v, published %t", err, published)
	}
	models, _ := provider.GetModels()
	if len(models) != 1 || models[0].ID != own[1].ID {
		t.Fatalf("restored models = %v, want only %s", len(models), own[1].ID)
	}
}
