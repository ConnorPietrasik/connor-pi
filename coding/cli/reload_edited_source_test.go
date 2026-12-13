package cli

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
	"github.com/Pi-in-Go/PiG/internal/testenv"
)

// reloadSourceProbe is one extension whose factory logs the version its helper source file defines and whose /rl command awaits the reload. entry is the path that -e names and version the file the test edits, both relative to the probe directory; build is the longest a cold build of the probe may take.
type reloadSourceProbe struct {
	name    string
	files   map[string]string
	entry   string
	version string
	build   time.Duration
}

func reloadSourceProbes(t *testing.T) []reloadSourceProbe {
	t.Helper()
	return []reloadSourceProbe{{
		name: "node-ts",
		files: map[string]string{
			"probe.ts":   "import { appendFileSync } from \"node:fs\";\nimport { VERSION } from \"./version\";\nexport default function (pi: any) {\n  appendFileSync(process.env.RELOAD_PROBE_LOG!, \"factory:\" + VERSION + \"\\n\");\n  pi.registerCommand(\"rl\", { description: \"Reload\", handler: async (_args: string, ctx: any) => { await ctx.reload(); } });\n}\n",
			"version.ts": "export const VERSION = \"v1\";\n",
		},
		entry:   "probe.ts",
		version: "version.ts",
	}, {
		name: "node-mjs",
		files: map[string]string{
			"probe.mjs":   "import { appendFileSync } from \"node:fs\";\nimport { VERSION } from \"./version.mjs\";\nexport default function (pi) {\n  appendFileSync(process.env.RELOAD_PROBE_LOG, \"factory:\" + VERSION + \"\\n\");\n  pi.registerCommand(\"rl\", { description: \"Reload\", handler: async (_args, ctx) => { await ctx.reload(); } });\n}\n",
			"version.mjs": "export const VERSION = \"v1\";\n",
		},
		entry:   "probe.mjs",
		version: "version.mjs",
	},
		{
			name: "go",
			files: map[string]string{
				"reloadprobego/go.mod":       "module example.test/reloadprobego\n\ngo 1.26\n\nrequire github.com/Pi-in-Go/PiG/extensions/sdk v0.0.0\n",
				"reloadprobego/extension.go": "package reloadprobego\n\nimport (\n\t\"os\"\n\n\tsdk \"github.com/Pi-in-Go/PiG/extensions/sdk\"\n)\n\nfunc Extension() *sdk.Extension {\n\tif file, err := os.OpenFile(os.Getenv(\"RELOAD_PROBE_LOG\"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {\n\t\t_, _ = file.WriteString(\"factory:\" + Version + \"\\n\")\n\t\t_ = file.Close()\n\t}\n\te := sdk.New(\"reloadprobego\")\n\te.Command(\"rl\", \"Reload\", func(ctx sdk.Context, _ string) error { return ctx.Reload() })\n\treturn e\n}\n",
				"reloadprobego/version.go":   "package reloadprobego\n\nconst Version = \"v1\"\n",
			},
			entry:   "reloadprobego",
			version: "reloadprobego/version.go",
		}}
}

// Pi's loader imports extensions through jiti with moduleCache: false (core/extensions/loader.ts:588-593 in Pi 1.5.2), so /reload runs a TypeScript extension's factory from the source as it is now, its local imports included: an -e extension edited after it loaded reloads the edit (probed with Pi 1.0.0 in RPC mode). Pi keeps an edited .mjs extension's old code, which Node's ES module cache holds; PiG evaluates it again (D93). PiG re-invokes the factory in the process that holds the extension. A Go extension's source identifies its build, so an edit rebuilds it.
func TestReloadRunsTheCurrentSourceOfACommandLineExtension(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the pig binary and starts Node and Go extensions")
	}
	for _, probe := range reloadSourceProbes(t) {
		t.Run(probe.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, content := range probe.files {
				path := filepath.Join(dir, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			home, cwd, sessionDir := t.TempDir(), t.TempDir(), t.TempDir()
			testenv.DisableGoTelemetryForChild(t, home)
			agentDir := filepath.Join(home, "pig")
			if err := os.MkdirAll(agentDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(agentDir, "settings.json"), []byte(`{"quietStartup":true}`), 0o600); err != nil {
				t.Fatal(err)
			}
			logPath := filepath.Join(t.TempDir(), "reload.log")
			// HOME is fresh, so keep the real cargo and rustup homes: their toolchain and crate registry, as other Rust
			// extension tests do. Without them cargo looks under the empty HOME.
			env := []string{rustHome("CARGO_HOME", ".cargo"), rustHome("RUSTUP_HOME", ".rustup"), "HOME=" + home, "PIG_HOME=" + filepath.Join(home, ".pig"), "PIG_CODING_AGENT_DIR=" + agentDir, "PIG_TEST_FAUX=1", "PIG_TEST_FAUX_SCENARIO=parity-basic", "PIG_OFFLINE=1", "RELOAD_PROBE_LOG=" + logPath}
			process := startRPCProcessAt(t, cwd, env, "--no-extensions", "--model", "test-faux/faux-1", "--session-dir", sessionDir, "-e", filepath.Join(dir, probe.entry))
			// The load and the reload each build the probe, so both waits allow its build.
			process.budget = probeWait(t, probe.build)
			awaitReloadLog(t, logPath, "factory:v1", process.budget)

			versionPath := filepath.Join(dir, filepath.FromSlash(probe.version))
			edited := strings.Replace(string(mustReadFile(versionPath)), "v1", "v2", 1)
			if err := os.WriteFile(versionPath, []byte(edited), 0o600); err != nil {
				t.Fatal(err)
			}
			process.sendJSON(map[string]any{"id": "reload", "type": "prompt", "message": "/rl"})
			process.await("the prompt response", func(r rpcRecord) bool { return isSuccessResponse(r, "reload") })
			// The reload ran the new factory before it answered, so the log needs no build allowance.
			awaitReloadLog(t, logPath, "factory:v2", testbudget.Wait(t))
			process.closeAndWait("reload source probe")

			if got, want := strings.Join(readReloadLog(t, logPath), "\n"), "factory:v1\nfactory:v2"; got != want {
				t.Fatalf("extension log:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// probeWait is the hang bound for a probe whose cold build may take up to build: the test budget, or build when that is longer, capped below the test's deadline as the budget is.
func probeWait(t *testing.T, build time.Duration) time.Duration {
	t.Helper()
	wait := testbudget.Wait(t)
	if build <= wait {
		return wait
	}
	deadline, hasDeadline := t.Deadline()
	capped, err := testbudget.Resolve(strconv.FormatInt(int64(build/time.Second), 10), time.Until(deadline), hasDeadline)
	if err != nil {
		t.Fatal(err)
	}
	return capped
}

// awaitReloadLog waits up to wait until the probe log holds line.
func awaitReloadLog(t *testing.T, logPath, line string, wait time.Duration) {
	t.Helper()
	deadline := time.Now().Add(wait)
	for !strings.Contains(string(mustReadFile(logPath)), line) {
		if time.Now().After(deadline) {
			t.Fatalf("the probe never logged %q; log:\n%s", line, mustReadFile(logPath))
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// rustHome is key=<value> for a cargo or rustup home: the environment's, or the default under the real home, for a test that
// passes a fresh HOME.
func rustHome(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return key + "=" + value
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return key + "="
	}
	return key + "=" + filepath.Join(home, fallback)
}
