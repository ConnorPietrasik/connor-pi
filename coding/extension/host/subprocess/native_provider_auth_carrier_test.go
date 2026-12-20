package subprocess

import (
	"testing"
)

// upstream: models.ts:164 Provider.auth. The carrier an extension's provider object registers with exposes the auth methods the extension declared,
// with the API-key and OAuth operations wired to the provider object's own auth callbacks, and none for a method it did not declare.
func TestNativeProviderCarrierExposesTheDeclaredAuth(t *testing.T) {
	cases := []struct {
		name          string
		auth          *ProviderObjectAuthDeclaration
		apiKey bool
	}{
		{"api key", &ProviderObjectAuthDeclaration{APIKey: &ProviderObjectAuthMethodDeclaration{Name: "Key"}}, true},
		{"undeclared", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			proxy := &nativeProviderProxy{declaration: NativeProviderDeclaration{ID: "p", Name: "P", Auth: tc.auth}}
			auth := proxy.carrier().Auth
			if (auth.APIKey != nil) != tc.apiKey {
				t.Fatalf("carrier auth = %+v, want apiKey=%v", auth, tc.apiKey)
			}
			if auth.APIKey != nil && (auth.APIKey.Name != "Key" || auth.APIKey.Resolve == nil) {
				t.Fatalf("apiKey auth = %+v", auth.APIKey)
			}
		})
	}
}
