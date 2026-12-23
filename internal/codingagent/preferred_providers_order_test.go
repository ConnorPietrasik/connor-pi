package codingagent

// pi: packages/coding-agent/src/core/preferred-providers.ts

import (
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

// This fork names no preferred provider, so these tests install one for the duration of the run: what they cover is the
// ordering (preferred partners first in list order, then every other provider alphabetically by name), not which
// providers upstream preferred.

func withPreferredProviders(t *testing.T, ids ...string) {
	t.Helper()
	saved := ai.PreferredProviderIDs
	ai.PreferredProviderIDs = ids
	t.Cleanup(func() { ai.PreferredProviderIDs = saved })
}

// Port of coding-agent test/preferred-providers.test.ts "compareProviders".
func TestCompareProvidersOrdersPreferredPartnersFirstThenTheRestByName(t *testing.T) {
	withPreferredProviders(t, "radius", "openrouter")
	providers := []providerRef{
		{ID: "zai", Name: "Z.AI"},
		{ID: "openrouter", Name: "OpenRouter"},
		{ID: "anthropic", Name: "Anthropic"},
		{ID: "radius", Name: "Radius"},
		{ID: "google", Name: "Google"},
	}
	slices.SortFunc(providers, compareProviders)
	var got []string
	for _, provider := range providers {
		got = append(got, provider.ID)
	}
	if want := []string{"radius", "openrouter", "anthropic", "google", "zai"}; !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
}

// With no preferred provider every provider orders by name alone.
func TestCompareProvidersOrdersEveryProviderByNameWithoutAPartner(t *testing.T) {
	withPreferredProviders(t)
	providers := []providerRef{
		{ID: "zai", Name: "Z.AI"},
		{ID: "openrouter", Name: "OpenRouter"},
		{ID: "anthropic", Name: "Anthropic"},
		{ID: "radius", Name: "Radius"},
		{ID: "google", Name: "Google"},
	}
	slices.SortFunc(providers, compareProviders)
	var got []string
	for _, provider := range providers {
		got = append(got, provider.ID)
	}
	if want := []string{"anthropic", "google", "openrouter", "radius", "zai"}; !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
}


