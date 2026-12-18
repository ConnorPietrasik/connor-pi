package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/tui"
)

type packageResourceFixture struct {
	cwd, agent string
	settings   *codingagent.SettingsManager
}

func newPackageResourceFixture(t *testing.T) packageResourceFixture {
	t.Helper()
	cwd, agent := physicalTempDir(t), t.TempDir()
	t.Setenv("HOME", cwd)
	t.Setenv("PIG_HOME", t.TempDir())
	t.Setenv("PIG_CODING_AGENT_DIR", agent)
	t.Setenv("PI_OFFLINE", "")
	t.Setenv("PIG_OFFLINE", "")
	return packageResourceFixture{cwd, agent, codingagent.NewSettingsManager(cwd, agent)}
}
func (f packageResourceFixture) items(t *testing.T) []codingagent.ResourceSourceInfo {
	t.Helper()
	infos := resourceSourceInfoProvider(f.cwd, f.agent, f.settings, Args{})()
	items := make([]codingagent.ResourceSourceInfo, 0, len(infos))
	for _, info := range infos {
		items = append(items, info)
	}
	return items
}
func writePackageResource(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
func requirePackageResource(t *testing.T, items []codingagent.ResourceSourceInfo, path string, kind tui.ResourceType, enabled bool) codingagent.ResourceSourceInfo {
	t.Helper()
	for _, item := range items {
		if item.Path == path && item.ResourceType == string(kind) && item.Enabled == enabled {
			return item
		}
	}
	t.Fatalf("missing %s resource path=%s enabled=%t: %+v", kind, path, enabled, items)
	return codingagent.ResourceSourceInfo{}
}

func TestPackageSkillMetadataOriginalCases(t *testing.T) {
	for _, tc := range []struct{ name, base, scope, skill, description string }{
		// .upstream/v0.87.1/packages/coding-agent/test/package-manager.test.ts:301
		{"should use the agent dir as baseDir for user .pi/agent skills", "agent", "user", "user-pi", "user pi"},
		// .upstream/v0.87.1/packages/coding-agent/test/package-manager.test.ts:314
		{"should use the project .pi dir as baseDir for project .pi skills", "project", "project", "project-pi", "project pi"},
		// .upstream/v0.87.1/packages/coding-agent/test/package-manager.test.ts:328
		{"should use ~/.agents as baseDir for user .agents skills", "agents", "user", "user-agents", "user agents"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newPackageResourceFixture(t)
			base := f.agent
			if tc.base == "project" {
				base = filepath.Join(f.cwd, codingagent.CONFIG_DIR_NAME)
			}
			if tc.base == "agents" {
				base = filepath.Join(f.cwd, ".agents")
			}
			path := filepath.Join(base, "skills", tc.skill, "SKILL.md")
			writePackageResource(t, path, "---\nname: "+tc.skill+"\ndescription: "+tc.description+"\n---\n")
			item := requirePackageResource(t, f.items(t), path, tui.ResourceSkills, true)
			if item.Source != "auto" || item.Scope != tc.scope || item.BaseDir != base {
				t.Fatalf("metadata=%+v, want auto/%s/%s", item, tc.scope, base)
			}
		})
	}
	// .upstream/v0.87.1/packages/coding-agent/test/package-manager.test.ts:353
	t.Run("should use each project .agents dir as baseDir for project .agents skills", func(t *testing.T) {
		f := newPackageResourceFixture(t)
		repo := filepath.Join(f.cwd, "repo")
		f.cwd = filepath.Join(repo, "packages", "feature")
		if err := os.MkdirAll(f.cwd, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		bases := []string{filepath.Join(repo, ".agents"), filepath.Join(repo, "packages", ".agents")}
		for i, name := range []string{"repo", "package"} {
			writePackageResource(t, filepath.Join(bases[i], "skills", name, "SKILL.md"), "---\nname: "+name+"\ndescription: "+name+"\n---\n")
		}
		items := f.items(t)
		for i, name := range []string{"repo", "package"} {
			item := requirePackageResource(t, items, filepath.Join(bases[i], "skills", name, "SKILL.md"), tui.ResourceSkills, true)
			if item.Source != "auto" || item.Scope != "project" || item.BaseDir != bases[i] {
				t.Fatalf("metadata=%+v, want project base %s", item, bases[i])
			}
		}
	})
}
