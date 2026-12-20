package codingagent

// pi: packages/coding-agent/src/modes/interactive/components/oauth-selector.ts

import (
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/tui"
)

func TestLogoutIncludesStoredAPIKeyProviders(t *testing.T) {
	dir := t.TempDir()
	auth, err := ai.NewAuthStorage(dir + "/auth.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"openai", "removed-extension"} {
		if err := auth.Set(id, ai.Credential{Type: ai.CredentialAPIKey, Key: "fake"}); err != nil {
			t.Fatal(err)
		}
	}
	m := NewInteractiveMode(nil, InteractiveModeOptions{AgentDir: dir})
	options := m.oauthProviderList("logout")
	for _, id := range []string{"openai", "removed-extension"} {
		index := slices.IndexFunc(options, func(p tui.OAuthProvider) bool { return p.ID == id })
		if index < 0 {
			t.Errorf("missing stored provider %s", id)
			continue
		}
		selector := tui.NewOAuthSelectorComponent("logout", options[index:index+1], nil, nil)
		if text := plainRender(selector); !strings.Contains(text, "✓ configured") {
			t.Errorf("logout status: %s", text)
		}
	}
}
