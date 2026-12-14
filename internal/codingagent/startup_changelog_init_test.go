//go:build !pig_strip_changelog

package codingagent

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/coding/extension/host/inproc"
	"github.com/Pi-in-Go/PiG/coding/source"
)

// changelogSessionHandle is a Session handle whose agent is the only part init() reads for the changelog.
type changelogSessionHandle struct {
	InteractiveSessionHandle
	agent *agent.Agent
}

func (h changelogSessionHandle) Agent() *agent.Agent { return h.agent }

// interactive-mode.ts getExtensionChangelogUpdates (1384-1388) returns nothing, and records no package version, for a Session that holds messages.
func TestExtensionChangelogUpdatesFollowTheSessionMessages(t *testing.T) {
	packageRoot := t.TempDir()
	for name, content := range map[string]string{"CHANGELOG.md": extensionChangelogFixture, "package.json": `{"name":"pi-demo-extension","version":"1.0.0"}`} {
		if err := os.WriteFile(filepath.Join(packageRoot, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	info := PiSourceInfo{Path: filepath.Join(packageRoot, "a.ts"), Source: "npm:pi-demo-extension", Scope: "user", Origin: "package", BaseDir: packageRoot, ChangelogPath: filepath.Join(packageRoot, "CHANGELOG.md")}
	userMessage := agent.AgentMessage{User: &agent.UserMessage{Role: agent.RoleUser, Content: ai.UserContentBlocks{ai.TextContent{Text: "hello"}}}}
	for _, hasMessages := range []bool{false, true} {
		sm := NewInMemorySettingsManager(Settings{})
		started := mustNewAgent(agent.AgentOptions{})
		if hasMessages {
			started.SetMessages([]agent.AgentMessage{userMessage})
		}
		m := &InteractiveMode{opts: InteractiveModeOptions{
			SettingsManager: sm, SessionHandle: changelogSessionHandle{agent: started},
			ExtensionRunner: inproc.NewRunner([]extension.Extension{{Name: "demo", Path: info.Path, ResolvedPath: info.Path, SourceInfo: info}}, packageRoot),
		}}
		m.getExtensionChangelogUpdates()
		version, recorded := sm.GetExtensionChangelogVersion(source.GetSourcePackageKey(info.Source, info.Scope))
		if recorded != !hasMessages || (recorded && version != "1.0.0") {
			t.Fatalf("with messages %v the package version is recorded %v as %q, want it recorded only without messages", hasMessages, recorded, version)
		}
	}
}
