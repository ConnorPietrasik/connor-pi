package cli

import (
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/coding"
	"github.com/Pi-in-Go/PiG/coding/extension"
)

// A resource the loader gave no sourceInfo is placed by its path: under the Session's agent directory it is a user resource, under the project's config directory a project resource, anywhere else a local one (SlashCommandCatalog.defaultSourceInfo). The Session supplies both directories, so a catalog without them would call every such resource local.
func TestSessionSlashCommandsPlaceResourcesWithoutSourceInfoByTheSessionDirectories(t *testing.T) {
	t.Setenv("PIG_HOME", t.TempDir())
	t.Setenv("PIG_CODING_AGENT_DIR", t.TempDir())
	t.Setenv("PI_CODING_AGENT_DIR", t.TempDir())
	cwd := t.TempDir()
	services, err := coding.CreateAgentSessionServices(coding.CreateAgentSessionServicesOptions{CWD: cwd})
	if err != nil {
		t.Fatal(err)
	}
	live, err := coding.NewSession(services, coding.SessionOptions{NoSession: true, SkipBuiltinTools: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := live.Close(); err != nil {
			t.Error(err)
		}
	})
	userPrompt := filepath.Join(services.AgentDir(), "prompts", "mine.md")
	projectSkill := filepath.Join(cwd, ".pig", "skills", "lint", "SKILL.md")
	elsewhere := filepath.Join(t.TempDir(), "other.md")
	live.SetPromptResources(
		[]coding.PromptTemplate{{Name: "mine", FilePath: userPrompt}, {Name: "other", FilePath: elsewhere}},
		[]*coding.Skill{{Name: "lint", FilePath: projectSkill}},
	)
	got := map[string]extension.SourceInfo{}
	for _, command := range live.SlashCommands() {
		got[command.Name] = command.SourceInfo
	}
	if got["mine"].Scope != "user" || got["skill:lint"].Scope != "project" || got["other"].Scope == "user" || got["other"].Scope == "project" {
		t.Fatalf("scopes = user prompt %q, project skill %q, other prompt %q; want user, project and neither", got["mine"].Scope, got["skill:lint"].Scope, got["other"].Scope)
	}
}
