package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/packagemanager"

	"github.com/Pi-in-Go/PiG/coding/source"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

func packageQueryFixture(t *testing.T, reply string) (packageResourceFixture, string) {
	t.Helper()
	f := newPackageResourceFixture(t)
	log := filepath.Join(f.cwd, "commands")
	bin := t.TempDir()
	t.Setenv("PIG_PM_COMMANDS", log)
	// Git Bash's $PWD is an MSYS path (/tmp/...); pwd -W prints the Windows path.
	pwd := `"$PWD"`
	if runtime.GOOS == "windows" {
		pwd = `"$(pwd -W)"`
	}
	for _, name := range []string{"npm", "git", "mise"} {
		writeStubScript(t, filepath.Join(bin, name), fmt.Sprintf("#!/bin/sh\nprintf '%%s|%%s\\n' %s \"$*\" >> \"$PIG_PM_COMMANDS\"\nprintf '%%s\\n' '%s'\n", pwd, reply))
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return f, log
}
func requireNoPackageQuery(t *testing.T, log string) {
	t.Helper()
	if data, err := os.ReadFile(log); !os.IsNotExist(err) {
		t.Fatalf("unexpected command file: %q err=%v", data, err)
	}
}

func TestPackageUpdateLookupPrefixesOriginal(t *testing.T) {
	for _, tc := range []struct{ input, configured string }{
		// .upstream/v0.87.1/packages/coding-agent/test/package-manager.test.ts:2487
		{"example", "npm:example"},
		// .upstream/v0.87.1/packages/coding-agent/test/package-manager.test.ts:2495
		{"github.com/example/repo", "git:github.com/example/repo"},
	} {
		t.Run("should suggest source prefix for "+tc.input, func(t *testing.T) {
			f := newPackageResourceFixture(t)
			if err := f.settings.SetProjectPackages([]codingagent.PackageSource{{Source: tc.configured}}); err != nil {
				t.Fatal(err)
			}
			err := packageManagerFor(f.cwd, f.settings, nil).Update(tc.input)
			want := "No matching package found for " + tc.input + ". Did you mean " + tc.configured + "?"
			if err == nil || err.Error() != want {
				t.Fatalf("error=%v, want %q", err, want)
			}
		})
	}
}

func TestPackageAvailableUpdatesOriginal(t *testing.T) {
	// .upstream/v0.87.1/packages/coding-agent/test/package-manager.test.ts:2560
	t.Run("should not check package updates when offline", func(t *testing.T) {
		f, log := packageQueryFixture(t, "")
		t.Setenv("PI_OFFLINE", "1")
		if got := packagemanager.NewPackageManager(packagemanager.PackageManagerOptions{CWD: f.cwd, SettingsManager: f.settings}).CheckForAvailableUpdates(); !reflect.DeepEqual(got, []packagemanager.PackageUpdate{}) {
			t.Fatalf("updates=%v, want []", got)
		}
		requireNoPackageQuery(t, log)
	})
	for _, tc := range []struct {
		name, installed, latest string
		want                    []packagemanager.PackageUpdate
	}{
		// .upstream/v0.87.1/packages/coding-agent/test/package-manager.test.ts:2569
		{"should report updates for installed unpinned npm packages", "1.0.0", `"1.2.3"`, []packagemanager.PackageUpdate{{Source: "npm:example", DisplayName: "example", Type: "npm", Scope: "project"}}},
		// .upstream/v0.87.1/packages/coding-agent/test/package-manager.test.ts:2588
		{"should not report npm updates when installed version is newer than registry version", "2.0.0", `"1.9.0"`, []packagemanager.PackageUpdate{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, _ := packageQueryFixture(t, tc.latest)
			writePackageResource(t, filepath.Join(f.cwd, codingagent.CONFIG_DIR_NAME, "npm", "node_modules", "example", "package.json"), `{"name":"example","version":"`+tc.installed+`"}`)
			if err := f.settings.SetProjectPackages([]codingagent.PackageSource{{Source: "npm:example"}}); err != nil {
				t.Fatal(err)
			}
			got := packagemanager.NewPackageManager(packagemanager.PackageManagerOptions{CWD: f.cwd, SettingsManager: f.settings}).CheckForAvailableUpdates()
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("updates=%+v, want %+v", got, tc.want)
			}
			rows := make([][]string, 0, len(got))
			for _, update := range got {
				rows = append(rows, []string{update.Source, update.DisplayName, update.Type, update.Scope})
			}
			raw, err := json.Marshal(rows)
			if err != nil {
				t.Fatal(err)
			}
			fmt.Printf("AVAILABLE_UPDATES %s\n", raw)
		})
	}
	// .upstream/v0.87.1/packages/coding-agent/test/package-manager.test.ts:2600
	t.Run("should skip pinned packages when checking for updates", func(t *testing.T) {
		f, log := packageQueryFixture(t, "")
		writePackageResource(t, filepath.Join(f.cwd, codingagent.CONFIG_DIR_NAME, "npm", "node_modules", "example", "package.json"), `{"name":"example","version":"1.0.0"}`)
		if err := os.MkdirAll(filepath.Join(f.cwd, codingagent.CONFIG_DIR_NAME, "git", "github.com", "example", "repo"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := f.settings.SetProjectPackages([]codingagent.PackageSource{{Source: "npm:example@1.0.0"}, {Source: "git:github.com/example/repo@v1"}}); err != nil {
			t.Fatal(err)
		}
		if got := packagemanager.NewPackageManager(packagemanager.PackageManagerOptions{CWD: f.cwd, SettingsManager: f.settings}).CheckForAvailableUpdates(); !reflect.DeepEqual(got, []packagemanager.PackageUpdate{}) {
			t.Fatalf("updates=%v, want []", got)
		}
		requireNoPackageQuery(t, log)
	})
}

func TestPackageLatestVersionCommandsOriginal(t *testing.T) {
	for _, tc := range []struct {
		name, spec    string
		command, argv []string
	}{
		// .upstream/v0.87.1/packages/coding-agent/test/package-manager.test.ts:2619
		{"should use npm view to fetch latest version", "example", nil, []string{"view", "example", "version", "--json"}},
		// .upstream/v0.87.1/packages/coding-agent/test/package-manager.test.ts:2632
		{"should use npmCommand argv for npm update checks", "@scope/pkg", []string{"mise", "exec", "node@20", "--", "npm"}, []string{"exec", "node@20", "--", "npm", "view", "@scope/pkg", "version", "--json"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, log := packageQueryFixture(t, `"1.2.3"`)
			if tc.command != nil {
				if err := f.settings.SetNpmCommand(tc.command); err != nil {
					t.Fatal(err)
				}
			}
			ref, err := source.Parse("npm:"+tc.spec, source.Options{})
			if err != nil {
				t.Fatal(err)
			}
			latest, err := packagemanager.GetLatestNpmVersion(f.cwd, f.settings, ref, false)
			if err != nil || latest != "1.2.3" {
				t.Fatalf("latest=%s err=%v", latest, err)
			}
			data, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			// D79 keeps metadata commands in the owning managed npm root so project-local configuration cannot alter registry queries.
			// The stub logs the shell's $PWD, which is the physical directory (macOS /var is /private/var).
			dir, argv, _ := strings.Cut(string(data), "|")
			if want := strings.Join(tc.argv, " ") + "\n"; canonicalTestPath(t, dir) != canonicalTestPath(t, filepath.Join(f.agent, "npm")) || argv != want {
				t.Fatalf("command=%q, want %q", data, filepath.Join(f.agent, "npm")+"|"+want)
			}
		})
	}
}
