package ai

// Provider auth methods. Every provider authenticates with an API key: a
// stored credential wins, otherwise the provider's derived environment
// variable resolves. models.json supplies a provider's own apiKey on top
// of this base.

import (
	"context"
	"fmt"
)

// EnvAPIKeyAuth is standard API-key auth: a stored credential key wins,
// otherwise the first set environment variable resolves.
func EnvAPIKeyAuth(name string, envVars ...string) *APIKeyAuth {
	return &APIKeyAuth{
		Name:  name,
		Login: envAPIKeyLogin(name),
		Resolve: func(ctx context.Context, input APIKeyAuthInput) (*AuthResult, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if input.Credential != nil && input.Credential.Key != "" {
				return &AuthResult{Auth: ModelAuth{APIKey: input.Credential.Key}, Env: input.Credential.Env, Source: "stored credential"}, nil
			}
			for _, envVar := range envVars {
				value, ok := input.Ctx.Env(envVar)
				if ctx.Err() != nil {
					return nil, context.Cause(ctx)
				}
				if ok && value != "" {
					return &AuthResult{Auth: ModelAuth{APIKey: value}, Source: envVar}, nil
				}
			}
			return nil, nil
		},
	}
}

// BuiltinProviderAuth returns the auth methods for any provider id: an
// API-key method backed by the stored credential and the provider's derived
// environment variable. There is no per-provider auth table.
func BuiltinProviderAuth(providerID string) (ProviderAuth, error) {
	if providerID == "" {
		return ProviderAuth{}, fmt.Errorf("no built-in auth for empty provider id")
	}
	return ProviderAuth{APIKey: EnvAPIKeyAuth(providerID+" API key", getAPIKeyEnvVars(providerID)...)}, nil
}