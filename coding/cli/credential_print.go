package cli

// Mirrors upstream packages/coding-agent/src/cli/credential-print.ts.

import (
	"context"
	"fmt"
	"strings"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

type printableProvider struct {
	id    string
	model *codingagent.RuntimeModel
}

type printedCredential struct {
	providerID string
	value      string
}

// ResolveCredentialForPrint resolves one configured provider's API key for
// `auth print-api-key`, through the normal request-auth path. The resolved
// key is the bearer token the provider's requests send.
func ResolveCredentialForPrint(ctx context.Context, flags Args, rawArgs []string, runtime *codingagent.RequestAuthRuntime) (string, error) {
	target, err := ValidateAuthCommandArgs(flags, rawArgs, AuthCommandAPIKey)
	if err != nil {
		return "", err
	}
	infos, err := runtime.ListCredentials(ctx)
	if err != nil {
		return "", err
	}
	credentialTypes := make(map[string]ai.CredentialType, len(infos))
	for _, info := range infos {
		credentialTypes[info.ProviderID] = info.Type
	}
	providers, err := printableProviders(target, runtime, credentialTypes)
	if err != nil {
		return "", err
	}

	var credentials []printedCredential
	for _, provider := range providers {
		overrides := ai.AuthResolutionOverrides{}
		var auth *ai.AuthResult
		if provider.model != nil {
			auth, err = runtime.GetModelAuth(ctx, *provider.model, overrides)
		} else {
			auth, err = runtime.GetAuth(ctx, provider.id, overrides)
		}
		if err != nil {
			return "", err
		}
		if value := GetAuthCredential(auth); value != "" {
			credentials = append(credentials, printedCredential{providerID: provider.id, value: value})
		}
	}

	switch len(credentials) {
	case 1:
		return credentials[0].value, nil
	case 0:
		return "", authCommandError("No usable API key is configured")
	}
	ids := make([]string, len(credentials))
	for index, credential := range credentials {
		ids[index] = credential.providerID
	}
	return "", authCommandError("Multiple configured providers matched (%s). Specify --provider.", strings.Join(ids, ", "))
}

// printableProviders selects the provider named by --provider, or every
// provider with a stored credential whose catalog has the --model model.
func printableProviders(target AuthCommandTarget, runtime *codingagent.RequestAuthRuntime, credentialTypes map[string]ai.CredentialType) ([]printableProvider, error) {
	if target.Provider != "" {
		provider := runtime.GetProvider(target.Provider)
		if provider == nil {
			return nil, authCommandError(`Unknown provider "%s". Use --list-models to see available providers.`, target.Provider)
		}
		if target.Model == "" {
			return []printableProvider{{id: provider.ID}}, nil
		}
		resolved := ResolveCliModel(provider.ID, target.Model, "", false, runtime)
		if resolved.Error != "" || resolved.Model == nil {
			message := resolved.Error
			if message == "" {
				message = "Unable to resolve the requested provider/model"
			}
			return nil, &AuthCommandError{Message: message}
		}
		return []printableProvider{{id: provider.ID, model: resolved.Model}}, nil
	}
	var providers []printableProvider
	models := runtime.GetModels("")
	for _, provider := range runtime.GetProviders() {
		if _, stored := credentialTypes[provider.ID]; !stored && !runtime.HasConfiguredAuth(provider.ID) {
			continue
		}
		resolved := codingagent.ResolveModelReference(
			codingagent.ModelReferenceRequest{Text: target.Model, Provider: provider.ID, ThinkingSuffix: codingagent.ThinkingSuffixStrict, Fuzzy: true},
			models,
			func(string) bool { return true },
		)
		if resolved.Status == codingagent.ModelReferenceResolved {
			providers = append(providers, printableProvider{id: provider.ID, model: resolved.Model})
		}
	}
	if len(providers) == 0 {
		return nil, authCommandError(`Model "%s" not found. Use --list-models to see available models.`, target.Model)
	}
	return providers, nil
}

// createCredentialPrintRuntime mirrors the ModelRuntime.create call of
// upstream runAuthCommand for credential printing: file-backed credentials,
// models.json, and a local availability pass.
func createCredentialPrintRuntime(ctx context.Context, agentDir string) (*codingagent.RequestAuthRuntime, error) {
	credentials, err := ai.NewAuthStorage(authJSONPath(agentDir))
	if err != nil {
		return nil, fmt.Errorf("open credentials: %w", err)
	}
	return codingagent.NewRequestAuthRuntime(ctx, codingagent.RequestAuthRuntimeOptions{
		Credentials:     credentials,
		AgentDir:        agentDir,
		RefreshOnCreate: true,
	})
}
