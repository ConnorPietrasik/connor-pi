package cli

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/packagecontent"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// Ports packages/coding-agent/test/suite/regressions/7187-malformed-package-manifest.test.ts.
func TestMalformedPackageManifestUpstream7187(t *testing.T) {
	root := t.TempDir()
	agentDir := filepath.Join(root, "agent")
	packageDir := filepath.Join(agentDir, "npm", "node_modules", "bad-package")
	skillPath := filepath.Join(packageDir, "skills", "bad", "SKILL.md")
	promptPath := filepath.Join(packageDir, "prompts", "valid.md")
	writeStartupFixtureFile(t, skillPath, "---\nname: bad\ndescription: Must not load\n---\n")
	writeStartupFixtureFile(t, promptPath, "Valid prompt\n")
	writeStartupFixtureFile(t, filepath.Join(packageDir, "package.json"), `{"name":"bad-package","version":"1.0.0","pi":{"skills":"./skills","prompts":["./prompts"]}}`)
	sm := codingagent.NewSettingsManager(root, agentDir)
	if err := sm.SetPackages([]codingagent.PackageSource{{Source: "npm:bad-package"}}); err != nil {
		t.Fatal(err)
	}
	if err := validateConfiguredPackagesForStartup(root, sm, allScopesLoadExtensions); err != nil {
		t.Fatal(err)
	}
	for _, skill := range collectPackageSkillPaths(root, sm, nil) {
		if packagecontent.SkillFile(skill) == skillPath {
			t.Fatal("invalid skills field loaded its conventional skill")
		}
	}
	if prompts := collectPackagePromptPaths(root, sm); !slices.Contains(prompts, promptPath) {
		t.Fatalf("valid prompt lost: %v", prompts)
	}
}
