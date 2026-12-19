package codingagent

import (
	"context"
	"github.com/Pi-in-Go/PiG/ai"
)

type cancellableLoginProvider struct {
	parityOAuthProvider
	stopped chan struct{}
}

func (p cancellableLoginProvider) LoginContext(ctx context.Context, callbacks ai.OAuthLoginCallbacks) (ai.OAuthCredentials, error) {
	defer close(p.stopped)
	_, err := callbacks.OnPromptContext(ctx, ai.OAuthPrompt{Message: "Enter login code:"})
	return ai.OAuthCredentials{}, err
}
