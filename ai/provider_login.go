package ai

// Ports packages/ai/src/providers/amazon-bedrock.ts
// Ports packages/ai/src/providers/google-vertex.ts
// Ports packages/ai/src/providers/cloudflare-auth.ts

import (
	"context"
	"encoding/json"
)

func promptAPIKey(ctx context.Context, interaction AuthInteraction, message string) (Credential, error) {
	key, err := interaction.Prompt(ctx, AuthSecretPrompt{Message: message})
	if err != nil {
		return Credential{}, err
	}
	credential := Credential{Type: CredentialAPIKey, Key: key}
	if key == "" {
		credential.Extra = map[string]json.RawMessage{"key": json.RawMessage(`""`)}
	}
	return credential, nil
}
