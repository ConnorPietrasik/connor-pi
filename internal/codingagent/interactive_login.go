package codingagent

// Ports packages/coding-agent/src/modes/interactive/interactive-mode.ts

import (
	"context"
	"path/filepath"
	"time"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/sortx"
	"github.com/Pi-in-Go/PiG/tui"
)

func (m *InteractiveMode) providerAuth(id string) ai.ProviderAuth {
	if registry := m.opts.ModelRegistry; registry != nil {
		if provider := registry.GetProvider(id); provider != nil {
			return provider.Auth
		}
		auth, _, _ := registry.registryAuthConfig(id)
		return auth
	}
	auth, _ := ai.BuiltinProviderAuth(id)
	return auth
}

func (m *InteractiveMode) getLogoutProviderOptions() ([]tui.OAuthProvider, error) {
	auth, err := ai.NewAuthStorage(filepath.Join(m.opts.AgentDir, "auth.json"))
	if err != nil {
		return nil, err
	}
	// listCredentials({ signal: AbortSignal.timeout(15_000) }) (interactive-mode.ts:5836) yields the providers in auth.json's member order, which the stable
	// name sort below keeps for equal names. With a signal, a failed reload is an error rather than the last snapshot (auth-storage.ts:431-432).
	//portlint:allow ctxbackground AbortSignal.timeout(15_000) is the listing's only abort; it is not tied to the mode or a caller (interactive-mode.ts:5836)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	listed, err := auth.List(ctx)
	if err != nil {
		return nil, err
	}
	var providers []tui.OAuthProvider
	for _, info := range listed {
		id, credential := info.ProviderID, info
		name := buildAuthProviderName(id)
		if registry := m.opts.ModelRegistry; registry != nil {
			if provider := registry.GetProvider(id); provider != nil {
				name = provider.Name
			}
		}
		providers = append(providers, tui.OAuthProvider{ID: id, Name: name, AuthType: string(credential.Type), Status: &ai.AuthCheck{Type: credential.Type, Source: "stored credential"}})
	}
	sortAuthProviders(providers)
	return providers, nil
}

// authSubscriptionArg passes an option's subscription flag as Pi's optional argument: nil is undefined.
func authSubscriptionArg(subscription *bool) []bool {
	if subscription == nil {
		return nil
	}
	return []bool{*subscription}
}

// sortAuthProviders orders providers as Pi's `.sort(compareProviders)` does: preferred partners first, then the rest
// alphabetically by name. The sort is stable, so a provider's account option stays above its API key option.
func sortAuthProviders(providers []tui.OAuthProvider) {
	sortx.Stable(providers, func(a, b tui.OAuthProvider) int {
		return compareProviders(providerRef{ID: a.ID, Name: a.Name}, providerRef{ID: b.ID, Name: b.Name})
	})
}


type loginProviderCompletionOption struct {
	id, name  string
	authTypes []string
	// subscription is Pi's optional subscription argument of formatAuthSelectorProviderType: empty is undefined.
	subscription []bool
}



