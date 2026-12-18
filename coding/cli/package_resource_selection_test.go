package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

func BenchmarkConfiguredPackageResources(b *testing.B) {
	cwd, agent, root := b.TempDir(), b.TempDir(), b.TempDir()
	b.Setenv("HOME", b.TempDir())
	b.Setenv("PIG_HOME", b.TempDir())
	const members = 32
	for i := range members {
		for _, kind := range []string{"extensions", "prompts", "skills"} {
			name, content := fmt.Sprintf("%s/%02d.md", kind, i), "prompt"
			switch kind {
			case "extensions":
				name, content = fmt.Sprintf("extensions/%02d.ts", i), "export default function() {}"
			case "skills":
				name, content = fmt.Sprintf("skills/%02d/SKILL.md", i), fmt.Sprintf("---\nname: skill-%02d\ndescription: benchmark\n---\n", i)
			}
			path := filepath.Join(root, name)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				b.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				b.Fatal(err)
			}
		}
	}
	sm := codingagent.NewSettingsManager(cwd, agent)
	if err := sm.SetPackages([]codingagent.PackageSource{{Source: root}}); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		items, err := collectConfigResourceItems(cwd, agent, sm)
		if err != nil {
			b.Fatal(err)
		}
		packageItems := 0
		for _, item := range items {
			if item.Origin == "package" {
				packageItems++
			}
		}
		if packageItems != members*3 {
			b.Fatalf("Package resources=%d, want %d", packageItems, members*3)
		}
	}
}
