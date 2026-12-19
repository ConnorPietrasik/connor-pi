package codingagent

import (
	"testing"

	"github.com/Pi-in-Go/PiG/internal/benchalloc"

	"github.com/Pi-in-Go/PiG/ai"
)

// BenchmarkRequestAuthProviderProjection composes provider metadata and checks
// auth. Per-call allocations are dominated by composing the Radius baseline
// catalog, so allocs/op is reported per 1,000 Radius entries (internal/benchalloc)
// and catalog refreshes do not move the row.
func BenchmarkRequestAuthProviderProjection(b *testing.B) {
	credentials := ai.NewInMemoryAuthStorage(map[string]ai.Credential{
		"groq": {Type: ai.CredentialAPIKey, Key: "benchmark-key"},
	})
	initial, err := NewRequestAuthRuntime(b.Context(), RequestAuthRuntimeOptions{Credentials: credentials})
	if err != nil {
		b.Fatal(err)
	}
	radiusProvider := initial.GetProvider(RadiusProviderID)
	if radiusProvider == nil {
		b.Fatal("missing radius provider")
	}
	entries := len(radiusProvider.models)
	b.Run("per-1000-entries", func(b *testing.B) {
		benchalloc.Per1000Entries(b, entries, func() {
			runtime, err := NewRequestAuthRuntime(b.Context(), RequestAuthRuntimeOptions{Credentials: credentials})
			if err != nil {
				b.Fatal(err)
			}
			provider := runtime.GetProvider("groq")
			if provider == nil || provider.Name != "Groq" {
				b.Fatal("missing provider identity")
			}
			check, err := runtime.CheckAuth(b.Context(), provider.ID)
			if err != nil || check == nil || check.Type != ai.CredentialAPIKey {
				b.Fatalf("auth = %v, %v", check, err)
			}
		})
	})
}
