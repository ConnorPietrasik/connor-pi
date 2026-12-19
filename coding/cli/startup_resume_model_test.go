package cli

import (
	"os"
	"testing"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// The startup model decision and runtime construction share the same opened log; a second open could lose a selected cwd or re-read changing history.
func TestStartupResumeReusesOpenedSessionManager(t *testing.T) {
	services := testServices(t, t.TempDir())
	storage := codingagent.NewSessionManagerWithDir(services.CWD(), t.TempDir())
	history, err := storage.Create("startup-shared-log", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := history.AppendThinkingLevelChange("low"); err != nil {
		t.Fatal(err)
	}
	if _, err := history.AppendMessage(agent.AgentMessage{User: &agent.UserMessage{Role: agent.RoleUser, Content: ai.UserContentBlocks{ai.TextContent{Text: "saved"}}}}); err != nil {
		t.Fatal(err)
	}
	// The user message above already created the file (Pi 0.99.1 _hasConversation); the assistant turn completes the saved history.
	if _, err := history.AppendMessage(agent.AgentMessage{Assistant: &agent.AssistantMessage{Role: agent.RoleAssistant, Provider: "openai", ModelID: "gpt-4o", API: ai.APIOpenAIResponses, Content: []ai.AssistantContentBlock{ai.TextContent{Text: "saved answer"}}, StopReason: ai.StopReasonStop}}); err != nil {
		t.Fatal(err)
	}
	cwd := t.TempDir()
	flags := Args{sessionCwdOverride: &cwd}
	selection := startupSessionSelection{runtimeCWD: services.CWD(), resumePath: history.Path()}
	if err := selection.loadSession(flags); err != nil {
		t.Fatal(err)
	}
	manager := selection.manager
	if manager == nil || manager.CWD() != cwd {
		t.Fatalf("selected manager=%v, want cwd %s", manager, cwd)
	}
	if err := os.Remove(history.Path()); err != nil {
		t.Fatal(err)
	}
	if err := selection.loadSession(flags); err != nil || selection.manager != manager {
		t.Fatalf("startup reopened the selected log: %v", err)
	}
	options := selection.startOptions(flags)
	if options.SessionManager != manager || options.CWDOverride == nil || *options.CWDOverride != cwd {
		t.Fatalf("runtime options lost selected manager/cwd: %+v", options)
	}
}

// storeStartupCredentials stores the credentials and runs the local refresh, as Pi's startup does with credentials auth.json already holds:
// ModelRuntime.create refreshes before session restore reads modelRuntime.hasConfiguredAuth from the published snapshot (sdk.ts:198-224).
func storeStartupCredentials(t *testing.T, services *coding.AgentSessionServices, keys map[string]string) {
	t.Helper()
	for provider, key := range keys {
		if err := services.Auth().Set(provider, ai.Credential{Type: ai.CredentialAPIKey, Key: key}); err != nil {
			t.Fatal(err)
		}
	}
	if result := services.ModelRuntime().Refresh(t.Context(), ai.ModelsRefreshOptions{AllowNetwork: new(false)}); len(result.Errors) > 0 {
		t.Fatal(result.Errors)
	}
}
