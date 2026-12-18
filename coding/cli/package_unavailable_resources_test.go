package cli

import (
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

func TestUnavailableNpmPackagesUseInheritedVersionForDeltas(t *testing.T) {
	// package-manager.ts:1259-1262 resolves project autoload deltas against the inherited user's source and install path, while retaining project metadata.
	for _, tc := range []struct {
		name, user, project string
		available           bool
	}{
		{"user-version-satisfied", "npm:example@1.0.0", "npm:example@2.0.0", true},
		{"user-version-unsatisfied", "npm:example@2.0.0", "npm:example@1.0.0", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cwd, settings, _ := installedVersionFixture(t, tc.user, `{"name":"example","version":"1.0.0"}`, false)
			path := filepath.Join(settings.AgentDir(), "npm", "node_modules", "example", "prompts", "example.md")
			writeNpmTrustFile(t, path, []byte("prompt"))
			if err := settings.SetProjectPackages([]codingagent.PackageSource{{Source: tc.project, Autoload: new(false), Prompts: []string{"+prompts/example.md"}}}); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PI_OFFLINE", "1")
			ensureConfiguredPackagesInstalled(cwd, settings.AgentDir(), settings)
			items, err := collectConfigResourceItems(cwd, settings.AgentDir(), settings)
			if err != nil {
				t.Fatal(err)
			}
			if tc.available {
				if len(items) != 1 || items[0].Path != path || items[0].Scope != "project" || items[0].Source != tc.project || !items[0].Enabled {
					t.Fatalf("inherited resource identity = %+v", items)
				}
			} else if len(items) != 0 {
				t.Fatalf("unsatisfied inherited source exposed resources: %+v", items)
			}
		})
	}
}
