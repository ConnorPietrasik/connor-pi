package codingagent

import (
	"context"
	"errors"
	"github.com/Pi-in-Go/PiG/ai"
)

type runtimeContextOAuthProbe struct {
	contextual chan context.Context
	legacy     chan struct{}
}

func (p *runtimeContextOAuthProbe) ID() string               { return "meta" }
func (p *runtimeContextOAuthProbe) Name() string             { return "Meta probe" }
func (p *runtimeContextOAuthProbe) UsesCallbackServer() bool { return false }
func (p *runtimeContextOAuthProbe) Login(ai.OAuthLoginCallbacks) (ai.OAuthCredentials, error) {
	return ai.OAuthCredentials{}, nil
}
func (p *runtimeContextOAuthProbe) RefreshToken(ai.OAuthCredentials) (ai.OAuthCredentials, error) {
	close(p.legacy)
	return ai.OAuthCredentials{}, errors.New("context-free refresh called")
}
func (p *runtimeContextOAuthProbe) RefreshTokenContext(ctx context.Context, _ ai.OAuthCredentials) (ai.OAuthCredentials, error) {
	p.contextual <- ctx
	<-ctx.Done()
	return ai.OAuthCredentials{}, ctx.Err()
}
func (p *runtimeContextOAuthProbe) GetAPIKey(credentials ai.OAuthCredentials) string {
	return credentials.Access
}
