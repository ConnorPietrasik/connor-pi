package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/packagemanager"
)

// scriptsFixture is a real-npm registry that serves a Package, and a dependency of that Package, whose postinstall
// script writes a sentinel file. A sentinel that exists after a Piglet command proves the command ran publisher code.
type scriptsFixture struct {
	sentinels string
	piglet    string
}

func (f scriptsFixture) ran(name string) bool {
	_, err := os.Stat(filepath.Join(f.sentinels, name))
	return err == nil
}

// newScriptsFixtureAt keeps PiG's home, and so npm's install root, below home. A home behind a symbolic link is how
// macOS names every temporary directory (/var is /private/var).
func newScriptsFixtureAt(t *testing.T, home string) scriptsFixture {
	t.Helper()
	if _, err := exec.LookPath("npm"); err != nil {
		t.Fatalf("npm is required: %v", err)
	}
	t.Setenv("PIG_HOME", home)
	t.Setenv("PIG_CODING_AGENT_DIR", filepath.Join(home, "agent"))
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(home, "agent"))
	t.Setenv("PIG_OFFLINE", "")
	t.Setenv("PI_OFFLINE", "")
	registry := newTarballRegistry(t)
	t.Setenv("npm_config_registry", registry.server.URL+"/")
	t.Setenv("npm_config_cache", t.TempDir())
	t.Setenv("npm_config_userconfig", filepath.Join(t.TempDir(), "npmrc"))
	t.Setenv("npm_config_update_notifier", "false")
	// The test proves what PiG asks npm to do, not what the machine's npm decides. Clear every npm switch that changes
	// lifecycle scripts, then state both policies: npm 12 blocks the scripts of a Package that allowScripts does not
	// cover, and any npm can ignore scripts by configuration.
	for _, name := range []string{"NPM_CONFIG_IGNORE_SCRIPTS", "NPM_CONFIG_ALLOW_SCRIPTS", "NPM_CONFIG_DANGEROUSLY_ALLOW_ALL_SCRIPTS", "NPM_CONFIG_STRICT_ALLOW_SCRIPTS"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("npm_config_ignore_scripts", "false")
	t.Setenv("npm_config_dangerously_allow_all_scripts", "true")
	t.Chdir(t.TempDir())

	sentinels := t.TempDir()
	t.Setenv("PIG_TEST_SENTINEL_DIR", sentinels)
	postinstall := "const fs = require('node:fs');\nfs.writeFileSync(require('node:path').join(process.env.PIG_TEST_SENTINEL_DIR, process.argv[2]), 'ran');\nfs.writeFileSync(require('node:path').join(__dirname, 'built.txt'), 'built');\n"
	author := t.TempDir()
	for name, body := range map[string]string{
		"dep/package.json":               `{"name":"scripts-dep","version":"1.0.0","scripts":{"postinstall":"node postinstall.js dep"}}`,
		"dep/postinstall.js":             postinstall,
		"pkg/package.json":               `{"name":"scripts-pkg","version":"1.0.0","license":"MIT","dependencies":{"scripts-dep":"1.0.0"},"scripts":{"postinstall":"node postinstall.js pkg"},"pi":{"extensions":["extensions/runner"]}}`,
		"pkg/postinstall.js":             postinstall,
		"pkg/extensions/runner/index.js": "export default function extension(pi) {}\n",
		"source/package.json":            `{"name":"scripts-piglet","version":"1.0.0","license":"MIT","scripts":{"postinstall":"node postinstall.js source"},"pig":{"piglet":"piglet.yaml"}}`,
		"source/postinstall.js":          postinstall,
		"source/piglet.yaml":             "name: scripted\npackages:\n  s: npm:scripts-pkg@1.0.0\nextensions:\n  - name: runner\n    origins: [package:s]\n",
		"scripted.yaml":                  "name: scripted\npackages:\n  s: npm:scripts-pkg@1.0.0\nextensions:\n  - name: runner\n    origins: [package:s]\n",
		"source/LICENSE":                 "MIT\n",
		"pkg/LICENSE":                    "MIT\n",
		"dep/LICENSE":                    "MIT\n",
	} {
		path := filepath.Join(author, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{"dep", "pkg", "source"} {
		registry.pack(filepath.Join(author, dir))
	}
	return scriptsFixture{sentinels: sentinels, piglet: filepath.Join(author, "scripted.yaml")}
}

// WithIgnoreScripts appends the one flag npm, pnpm and bun all read; without it the arguments are Pi's.
func TestInstallArgsIgnoreScriptsOnlyWhenAsked(t *testing.T) {
	root := "/managed/npm"
	for _, manager := range []string{"npm", "pnpm", "bun"} {
		plain := packagemanager.NpmInstallArgs(manager, "@scope/pkg@1.2.3", root, "")
		got := packagemanager.NpmInstallArgs(manager, "@scope/pkg@1.2.3", root, "", packagemanager.WithIgnoreScripts())
		if want := append(slices.Clone(plain), "--ignore-scripts"); !slices.Equal(got, want) {
			t.Errorf("%s install args = %v, want %v", manager, got, want)
		}
		if slices.Contains(plain, "--ignore-scripts") {
			t.Errorf("%s install args without the option = %v", manager, plain)
		}
	}
	registry := packagemanager.NpmInstallArgs("npm", "pkg", root, "https://npm.example.com/team", packagemanager.WithIgnoreScripts())
	if !slices.Equal(registry[len(registry)-3:], []string{"--registry", "https://npm.example.com/team", "--ignore-scripts"}) {
		t.Errorf("registry install args = %v", registry)
	}
	for _, command := range [][]string{nil, {"pnpm"}, {"bun"}, {"yarn"}} {
		sm := codingagent.NewSettingsManager(t.TempDir(), t.TempDir())
		if command != nil {
			if err := sm.SetNpmCommand(command); err != nil {
				t.Fatal(err)
			}
		}
		plain, err := packagemanager.GetGitDependencyInstallArgs(sm)
		if err != nil {
			t.Fatal(err)
		}
		got, err := packagemanager.GetGitDependencyInstallArgs(sm, packagemanager.WithIgnoreScripts())
		if want := append(slices.Clone(plain), "--ignore-scripts"); err != nil || !slices.Equal(got, want) {
			t.Errorf("%v git dependency args = %v, %v; want %v", command, got, err, want)
		}
	}
}
