package cli

// pi: packages/coding-agent/src/cli/auth-check.ts

import (
	"github.com/Pi-in-Go/PiG/ai"
)

type authCheckCtxKey struct{}

func expiredCodexStore() ai.CredentialStore {
	return ai.NewInMemoryAuthStorage(map[string]ai.Credential{"openai-codex": {Type: ai.CredentialOAuth, Access: "old-token", Refresh: "refresh-token", Expires: 0}})
}
