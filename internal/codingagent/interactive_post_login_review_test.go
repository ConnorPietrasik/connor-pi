package codingagent

import (
	"context"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/tui"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type externalPathLoginProvider struct {
	successfulLoginProvider
	path string
}

func (p externalPathLoginProvider) OAuthCredentialStatus() (ai.OAuthCredentialStatus, bool) {
	return ai.OAuthCredentialStatus{}, false
}
func (p externalPathLoginProvider) DeleteOAuthCredentials() (bool, error) { return false, nil }
func (p externalPathLoginProvider) StoreOAuthCredentials(ai.OAuthCredentials) (string, error) {
	return p.path, os.WriteFile(p.path, []byte("fixture credentials"), 0o600)
}

// External stores are PiG's contributed-auth capability (D40), not Pi's auth.json store.
func TestRegisteredOAuthLoginReportsReturnedCredentialPath(t *testing.T) {
	for _, providerID := range []string{"custom-store", "groq"} {
		t.Run(providerID, func(t *testing.T) {
			m := newPostLoginTestMode(t)
			m.layout = tui.NewContainer(m.chatContainer, m.editorContainer)
			path := filepath.Join(t.TempDir(), "external-credentials.json")
			provider := externalPathLoginProvider{successfulLoginProvider: successfulLoginProvider{parityOAuthProvider{id: providerID, name: "External Store"}}, path: path}
			if providerID == "groq" {
				m.opts.ModelRegistry.SetRuntimeAPIKey(providerID, "test-key")
			}
			if err := m.runLoginRegisteredOAuth(t.Context(), provider, testOAuthLoginName(provider), ""); err != nil {
				t.Fatal(err)
			}
			waitPostLoginStatus(t, m, "Credentials saved to")
			got := plainRender(m.chatContainer)
			if !strings.Contains(got, "Credentials saved to "+path) || strings.Contains(got, filepath.Join(m.opts.AgentDir, "auth.json")) {
				t.Fatalf("wrong credential location: %s", got)
			}
		})
	}
}

type blockedPostLoginHandle struct {
	recordingCompactHandle
	started, release chan struct{}
	afterMutation    bool
	persisted        []string
}

func (h *blockedPostLoginHandle) SetModel(model *ai.Model, options ...ModelMutationOptions) error {
	return h.setModel(model, options, func(mutate func() error) error { return mutate() })
}
func (h *blockedPostLoginHandle) SetModelOnMain(_ context.Context, model *ai.Model, options ModelMutationOptions, dispatch func(func() error) error) error {
	return h.setModel(model, []ModelMutationOptions{options}, dispatch)
}
func (h *blockedPostLoginHandle) setModel(model *ai.Model, options []ModelMutationOptions, dispatch func(func() error) error) error {
	login := model.ID == providerDefault("openai")
	if login && !h.afterMutation {
		close(h.started)
		<-h.release
	}
	if err := dispatch(func() error {
		h.agent.SetModel(model)
		if len(options) > 0 && options[0].Persist {
			h.persisted = append(h.persisted, model.ID)
		}
		return nil
	}); err != nil {
		return err
	}
	if login && h.afterMutation {
		close(h.started)
		<-h.release
	}
	return nil
}
