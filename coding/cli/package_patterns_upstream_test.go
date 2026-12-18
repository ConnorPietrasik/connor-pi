package cli

import (
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/tui"
)

// .upstream/v1.2.0/packages/coding-agent/test/package-manager.test.ts:1616 "should expand ~ in exclusion and exact patterns" (#10765).
func TestPackagePatternsExpandTildeUpstream(t *testing.T) {
	f := newPackageResourceFixture(t)
	t.Setenv("USERPROFILE", f.cwd) // os.UserHomeDir reads USERPROFILE on Windows; the fixture sets HOME to f.cwd
	skillsDir := filepath.Join(f.cwd, "extra", "skills")
	for _, name := range []string{"keep", "glob-excluded", "exact-excluded"} {
		writePackageResource(t, filepath.Join(skillsDir, name, "SKILL.md"), "---\nname: "+name+"\ndescription: "+name+"\n---\n")
	}
	if err := f.settings.SetSkillPaths([]string{"~/extra/skills", "!~/extra/skills/glob-*", "-~/extra/skills/exact-excluded"}); err != nil {
		t.Fatal(err)
	}
	items := f.items(t)
	requirePackageResource(t, items, filepath.Join(skillsDir, "keep", "SKILL.md"), tui.ResourceType("skills"), true)
	requirePackageResource(t, items, filepath.Join(skillsDir, "glob-excluded", "SKILL.md"), tui.ResourceType("skills"), false)
	requirePackageResource(t, items, filepath.Join(skillsDir, "exact-excluded", "SKILL.md"), tui.ResourceType("skills"), false)
}
