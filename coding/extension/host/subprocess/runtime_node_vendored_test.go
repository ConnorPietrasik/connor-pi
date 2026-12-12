package subprocess_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testenv"
)

// pinnedPiPackages is where `make parity-deps` installs the Pi
// release named by coding.PigVersion.
var pinnedPiPackages = filepath.Join("..", "..", "..", "..", "extensions", "sdk-ts", "node_modules", "@earendil-works", "pi-coding-agent")

func readPinned(t *testing.T, parts ...string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(append([]string{pinnedPiPackages}, parts...)...))
	if err != nil {
		t.Fatalf("read the pinned Pi package (run make parity-deps): %v", err)
	}
	return data
}

// What the vendored files are compared with is the pinned release plus the post-release fixes the release line carries
// (automation/gen/pi-post-release-backports.mjs, applied to the installed packages by automation/pin/oracle.py). An installed Pi that
// lacks a fix, or holds it twice, would make every comparison against it wrong, so the generator checks each file it covers.
func TestPinnedPiPackagesCarryTheRecordedFixesOnce(t *testing.T) {
	packages := make([]string, 0, 3)
	for _, name := range []string{"pi-ai", "pi-coding-agent", "pi-tui"} {
		dist := pinnedPackageDist[name]
		packages = append(packages, name+"="+filepath.Join(append([]string{pinnedPiPackages}, dist[:len(dist)-1]...)...))
	}
	script := filepath.Join("..", "..", "..", "..", "automation", "gen", "pi-post-release-backports.mjs")
	if out, err := exec.Command("node", append([]string{script, "--verify-packages"}, packages...)...).CombinedOutput(); err != nil {
		t.Fatalf("the installed Pi does not carry the post-release fixes once (run make parity-deps): %v\n%s", err, out)
	}
}

// vendoredImportRewrites lists, per vendored file, the one import line
// automation/gen/vendor-pi-dist.sh points at a vendored third-party copy.
// Every other vendored Pi file is the pinned release byte for byte.
var vendoredImportRewrites = map[string][2]string{
	"pi-coding-agent/core/tools/edit-diff.js": {`import * as Diff from "diff";`, `import * as Diff from "../../../../diff/libesm/index.js";`},
	"pi-coding-agent/utils/child-process.js":  {`import crossSpawn from "cross-spawn";`, `import crossSpawn from "../../../cross-spawn/index.js";`},
	"pi-tui/index.js":                         {`export { Marked } from "marked";`, `export { Marked } from "../../marked/lib/marked.esm.js";`},
	"pi-tui/utils.js": {`import { eastAsianWidth } from "get-east-asian-width";`,
		`import { eastAsianWidth } from "../../get-east-asian-width/index.js";`},
	"pi-tui/components/markdown.js": {`import { Marked, Tokenizer } from "marked";`,
		`import { Marked, Tokenizer } from "../../../marked/lib/marked.esm.js";`},
	"pi-ai/utils/json-parse.js": {`import { parse as partialParse } from "partial-json";`,
		`import { parse as partialParse } from "../../../partial-json/dist/index.js";`},
	"pi-ai/providers/schema-builders.js": {`import { obj, } from "@earendil-works/pi-schema";`,
		`import { obj, } from "../../pi-schema/index.js";`},
	"pi-ai/providers/compat-schema.js": {`import { arr, bool, nul, num, opt, str, union, } from "@earendil-works/pi-schema";`,
		`import { arr, bool, nul, num, opt, str, union, } from "../../pi-schema/index.js";`},
	"pi-ai/providers/model-schema.js": {`import { arr, int, nul, num, oneOf, opt, str, union, } from "@earendil-works/pi-schema";`,
		`import { arr, int, nul, num, oneOf, opt, str, union, } from "../../pi-schema/index.js";`},
	"pi-ai/api/openai-completions.impl.js": {`import OpenAI from "openai";`, `import OpenAI from "../../../openai-sdk-absent.mjs";`},
	"pi-ai/api/google-shared.js": {`import { FinishReason, FunctionCallingConfigMode, ThinkingLevel as GoogleSdkThinkingLevel, } from "@google/genai";`,
		`import { FinishReason, FunctionCallingConfigMode, ThinkingLevel as GoogleSdkThinkingLevel, } from "../../../google-genai-enums.mjs";`},
	"pi-ai/telemetry.js": {`import { createTypedMetrics, createTypedSpanStarter, defineTelemetrySchema, NOOP_TELEMETRY_CONTEXT, NOOP_TELEMETRY_METRICS, } from "@earendil-works/pi-telemetry";`,
		`import { createTypedMetrics, createTypedSpanStarter, defineTelemetrySchema, NOOP_TELEMETRY_CONTEXT, NOOP_TELEMETRY_METRICS, } from "../pi-telemetry/index.js";`},
	"pi-coding-agent/utils/shell.js": {`import { getBinDir } from "../config.js";`,
		`import { getBinDir } from "../../../pig-config.mjs";`},
	"pi-coding-agent/utils/frontmatter.js": {`import { parse } from "yaml";`,
		`import { parse } from "../../../yaml/index.js";`},
	"pi-coding-agent/modes/interactive/components/custom-editor.js": {`import { Editor, visibleWidth } from "@earendil-works/pi-tui";`,
		`import { Editor, visibleWidth } from "../../../../../pi-tui.mjs";`},
}

// settings-manager.js rewrites three imports: PiG's config paths (D2), the
// settings lock PiG's host shares, and pi-ai from the vendored root.
var vendoredSettingsManagerRewrites = [][2]string{
	{`import { DEFAULT_MAX_AGENT_RETRY_DELAY_MS } from "@earendil-works/pi-ai";`,
		`import { DEFAULT_MAX_AGENT_RETRY_DELAY_MS } from "../../pi-ai/index.js";`},
	{`import lockfile from "proper-lockfile";`, `import lockfile from "../../../proper-lockfile.mjs";`},
	{`import { CONFIG_DIR_NAME, getAgentDir } from "../config.js";`,
		`import { CONFIG_DIR_NAME, getAgentDir } from "../../../pig-config.mjs";`},
}

// vendoredAPIReexports lists the values a bridge stub also re-exports from
// Pi's own module of the implementation (vendoredAPIModules), so that
// `@earendil-works/pi-ai/api/<api>` exports them as under Pi.
var vendoredAPIReexports = map[string]string{
	"openai-completions": `export { convertMessages } from "./openai-completions.impl.js";` + "\n",
	"pi-messages":        `export { PiMessagesResponseError } from "./pi-messages.impl.js";` + "\n",
}

// vendoredBridgeHelperImports and vendoredBridgeHelperExports are what the openai-codex-responses stub adds: its three Codex WebSocket helpers come from the bridge, which reaches the Go cache of
// the provider-bridge child (Pi's keep them in process-local maps).
var vendoredBridgeHelperImports = map[string]string{"openai-codex-responses": ", bridgeCodexWebSocketHelpers"}
var vendoredBridgeHelperExports = map[string]string{
	"openai-codex-responses": "export const { closeOpenAICodexWebSocketSessions, getOpenAICodexWebSocketDebugStats, resetOpenAICodexWebSocketDebugStats } = bridgeCodexWebSocketHelpers();\n",
}

// vendoredBridgeStubs are pi-ai's builtin API implementations, which import
// vendor SDKs; each is a stub that loads PiG's bridge to its host providers.
var vendoredBridgeStubs = func() map[string]string {
	stubs := map[string]string{
		"pi-ai/api/openrouter-images.js": "// PiG: image generation has no host provider (D74); see automation/gen/vendor-pi-dist.sh.\n" +
			"import { bridgeImages } from \"../../../pi-ai-bridge.mjs\";\nexport const generateImages = bridgeImages(\"openrouter-images\");\n",
	}
	for _, api := range []string{"anthropic-messages", "azure-openai-responses", "bedrock-converse-stream", "google-generative-ai", "google-vertex",
		"mistral-conversations", "openai-codex-responses", "openai-completions", "openai-responses", "pi-messages"} {
		stubs["pi-ai/api/"+api+".js"] = "// PiG: the " + api + " implementation runs in PiG's host (D74); see automation/gen/vendor-pi-dist.sh.\n" +
			"import { bridgeApi" + vendoredBridgeHelperImports[api] + " } from \"../../../pi-ai-bridge.mjs\";\n" + vendoredAPIReexports[api] +
			"export const { stream, streamSimple } = bridgeApi(\"" + api + "\");\n" + vendoredBridgeHelperExports[api]
	}
	return stubs
}()

// vendoredAPIModules are Pi's own modules of the builtin API implementations the stubs re-export from, and google-shared: each is the pinned file
// (the value, relative to pi-ai/dist) with at most the one import line of a vendor SDK replaced (vendoredImportRewrites), pinned by the manifest's hash of the source.
var vendoredAPIModules = map[string]string{
	"pi-ai/api/pi-messages.impl.js":        "api/pi-messages.js",
	"pi-ai/api/openai-completions.impl.js": "api/openai-completions.js",
	"pi-ai/api/google-shared.js":           "api/google-shared.js",
}

// validation.js rewrites its two pi-schema imports.
var vendoredValidationRewrites = [][2]string{
	{`import { compile } from "@earendil-works/pi-schema";`, `import { compile } from "../../pi-schema/index.js";`},
	{`import { formats } from "@earendil-works/pi-schema/formats";`, `import { formats } from "../../pi-schema/formats/index.js";`},
}

// pinnedPackageDist is where each vendored package's dist/ lives in the
// pinned install, relative to pinnedPiPackages. Pi 1.2.0's coding agent no
// longer depends on chord, so make vendor-pi-dist vendors no chord dist.
var pinnedPackageDist = map[string][]string{
	"pi-tui":          {"node_modules", "@earendil-works", "pi-tui", "dist"},
	"pi-ai":           {"node_modules", "@earendil-works", "pi-ai", "dist"},
	"pi-coding-agent": {"dist"},
	"pi-agent-core":   {"node_modules", "@earendil-works", "pi-agent-core", "dist"},
	"pi-codemode":     {"node_modules", "@earendil-works", "pi-codemode", "dist"},
	"pi-mcp":          {"node_modules", "@earendil-works", "pi-mcp", "dist"},
	"pi-telemetry":    {"node_modules", "@earendil-works", "pi-telemetry", "dist"},
	"pi-schema":       {"node_modules", "@earendil-works", "pi-schema", "dist"},
}

// closureVendoredPackages are copied as the module graph reachable from
// pi-agent-core's entry (automation/gen/vendor-pi-closure.mjs): verbatim
// except that each bare import specifier names the vendored copy by a
// relative path.
var closureVendoredPackages = map[string]bool{"pi-agent-core": true, "pi-codemode": true, "pi-mcp": true}

var importSpecifierLine = regexp.MustCompile(`^((?:.*?\bfrom\s*|.*\bimport\(\s*|import\s*))"([^"]+)"(.*)$`)

// sameExceptBareImports reports whether got is want with only bare import
// specifiers rewritten to relative paths of files that exist beside the
// vendored module at path.
func sameExceptBareImports(t *testing.T, path string, got, want []byte) bool {
	t.Helper()
	gotLines, wantLines := strings.Split(string(got), "\n"), strings.Split(string(want), "\n")
	if len(gotLines) != len(wantLines) {
		return false
	}
	for i := range gotLines {
		if gotLines[i] == wantLines[i] {
			continue
		}
		g, w := importSpecifierLine.FindStringSubmatch(gotLines[i]), importSpecifierLine.FindStringSubmatch(wantLines[i])
		if g == nil || w == nil || g[1] != w[1] || g[3] != w[3] || strings.HasPrefix(w[2], ".") || !strings.HasPrefix(g[2], ".") {
			return false
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(path), filepath.FromSlash(g[2]))); err != nil {
			t.Errorf("%s imports %q for %q, which does not exist: %v", path, g[2], w[2], err)
			return false
		}
	}
	return true
}

// runPinnedComparison runs script under Node with the pinned package's entry
// point and the runtime's module as process.argv[1] and [2]. The script
// prints a difference and exits non-zero when the two disagree.
func runPinnedComparison(t *testing.T, pinnedEntry []string, shim, script string) {
	t.Helper()
	testenv.RequireSubprocess(t, "node-oracle")
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("node is required: %v", err)
	}
	readPinned(t, pinnedEntry...)
	pinned, err := filepath.Abs(filepath.Join(append([]string{pinnedPiPackages}, pinnedEntry...)...))
	if err != nil {
		t.Fatal(err)
	}
	shimPath, err := filepath.Abs(filepath.Join("runtime-node", "shims", shim))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), node, "--input-type=module", "--eval", script,
		"file://"+filepath.ToSlash(pinned), "file://"+filepath.ToSlash(shimPath))
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
}
