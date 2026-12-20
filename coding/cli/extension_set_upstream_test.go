package cli

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/coding/extension/host/subprocess"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// commandFactory is the Go counterpart of `(pi) => pi.registerCommand(name, { description, handler })`: the extension it returns
// registers one command. When onLoad is set it records the factory run, as the upstream tests' `loaded.push(name)` does.
func commandFactory(name, description string, onLoad func()) extension.ExtensionFactory {
	return func(pi extension.API) error {
		if onLoad != nil {
			onLoad()
		}
		if name != "" {
			pi.RegisterCommand(name, extension.CommandOptions{Description: description, Handler: func(context.Context, string) error { return nil }})
		}
		return nil
	}
}

func newExtensionSetTestLoader(t *testing.T, cwd, agentDir string, flags Args, inline ...extension.InlineExtension) *extensionSetHarness {
	t.Helper()
	return &extensionSetHarness{
		CWD: cwd, Settings: codingagent.NewSettingsManager(cwd, agentDir), Flags: flags, Inline: inline,
		AgentDir: agentDir, Mode: extension.ModeTUI,
	}
}

func reloadExtensionSet(t *testing.T, loader *extensionSetHarness, resolveTrust func(extensionSetResult) (bool, error)) *extensionSetResult {
	t.Helper()
	result, err := loader.Reload(context.Background(), resolveTrust)
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	t.Cleanup(result.Close)
	return result
}

func (r extensionSetResult) paths() []string {
	paths := make([]string, 0, len(r.Extensions))
	for _, ext := range r.Extensions {
		paths = append(paths, ext.Path)
	}
	return paths
}

func requirePaths(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("extension paths = %q, want %q", got, want)
	}
}

// Ports .upstream/v0.99.1/packages/coding-agent/test/resource-loader.test.ts:1085-1105 ("should skip built-in extensions disabled
// in settings"). Upstream's toMatchObject checks the path and source of the extension's sourceInfo.
func TestUpstreamResourceLoaderSkipsBuiltinExtensionsDisabledInSettings(t *testing.T) {
	root, cwd, agentDir := resourceExtensionFixture(t)
	writeResourceTestFiles(t, root, map[string]string{"agent/settings.json": `{"extensions":["-builtin:mcp"]}`})
	// A later built-in of one name wins (resource-loader.ts:378), so this mcp entry records whether the disabled built-in's factory ever runs.
	mcpRuns := 0
	result := loadProductionExtensionSetIn(t, cwd, agentDir, nil,
		extension.NamedInlineExtension{Name: "mcp", Builtin: true, Replaceable: true, Factory: commandFactory("", "", func() { mcpRuns++ })})
	var want []string
	for _, name := range cliBuiltinExtensionNames() {
		if name != "mcp" {
			want = append(want, "builtin:"+name)
		}
	}
	if mcpRuns != 0 {
		t.Errorf("the disabled built-in mcp factory ran %d times, want 0", mcpRuns)
	}
	requirePaths(t, result.paths(), want)
	for _, ext := range result.Extensions {
		if ext.Path != "builtin:llama.cpp" {
			continue
		}
		info := codingagent.PiSourceInfoValue(ext.SourceInfo)
		if info.Path != "builtin:llama.cpp" || info.Source != "builtin" {
			t.Errorf("sourceInfo = %+v, want path builtin:llama.cpp and source builtin", info)
		}
		if !ext.Hidden {
			t.Error("built-in extension is not hidden")
		}
	}
}

func jsonString(value string) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(encoded)
}

// packageExtensionConfigsFixture is the config of one extension of the package rooted at root, as collectPackageExtensionConfigs
// stamps it: origin "package" with the package root as its base directory.
func packageExtensionConfigsFixture(root string) []subprocess.ExtConfig {
	return []subprocess.ExtConfig{{Source: filepath.Join(root, "extensions", "a.ts"), SourceInfo: codingagent.PiSourceInfo{Path: filepath.Join(root, "extensions", "a.ts"), Source: root, Scope: "user", Origin: "package", BaseDir: root}, PackageRoot: root}}
}

// Ports .upstream/v0.99.1/packages/coding-agent/src/main.ts:797-800: a package warning is a warning diagnostic that names the
// package.json path, with no escaping.
func TestExtensionWarningDiagnosticsFormatPackageWarnings(t *testing.T) {
	got := extensionWarningDiagnostics([]extensionSetWarning{{Path: `/x/a"b/package.json`, Warning: "w1"}, {Path: "/y/package.json", Warning: "w2"}})
	want := []codingagent.AgentSessionRuntimeDiagnostic{
		{Type: "warning", Message: `Extension package "/x/a"b/package.json": w1`},
		{Type: "warning", Message: `Extension package "/y/package.json": w2`},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("diagnostics = %+v, want %+v", got, want)
	}
	if got := extensionWarningDiagnostics(nil); len(got) != 0 {
		t.Fatalf("diagnostics without warnings = %+v", got)
	}
}

// Ports .upstream/v0.99.1/packages/coding-agent/src/core/resource-loader.ts:706-735 with extensions/index.ts:8: `-e
// builtin:llama.cpp` names a known built-in extension, so the production built-in pass reports no "Unknown built-in extension"
// error for it (the llama host loads it); an unknown name still fails.
func TestProductionBuiltinPassAcceptsExplicitBuiltin(t *testing.T) {
	_, cwd, agentDir := resourceExtensionFixture(t)
	loader := &extensionSetLoader{CWD: cwd, Settings: codingagent.NewSettingsManager(cwd, agentDir), Inline: builtInExtensions,
		Flags: Args{NoExtensions: true, Extensions: []string{"builtin:tool-search", "builtin:missing"}}}
	_, errs, _ := loader.loadBuiltinsAfter(nil)
	if want := []extensionSetError{{Path: "builtin:missing", Error: "Unknown built-in extension: builtin:missing"}}; !slices.Equal(errs, want) {
		t.Fatalf("errors = %+v, want %+v", errs, want)
	}
}

// Ports .upstream/v0.99.1/packages/coding-agent/src/main.ts:793-796 with resource-loader.ts:717-733: a built-in extension's load
// error is reported as `Failed to load extension "<path>": <error>` with the bare error text; only file extensions carry the
// loader's own "Failed to load extension: " prefix (loader.ts:635).
func TestExtensionErrorDiagnosticsFormatBuiltinErrors(t *testing.T) {
	got := extensionErrorDiagnostics([]extensionSetError{{Path: "builtin:missing", Error: "Unknown built-in extension: builtin:missing"}, {Path: "builtin:mcp", Error: "boom"}})
	want := []codingagent.AgentSessionRuntimeDiagnostic{
		{Type: "error", Message: `Failed to load extension "builtin:missing": Unknown built-in extension: builtin:missing`},
		{Type: "error", Message: `Failed to load extension "builtin:mcp": boom`},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("diagnostics = %+v, want %+v", got, want)
	}
}

// resource-loader.ts:376-377 drops the built-in entries from extensionFactories, and loadExtensionFactories (:1138-1141) names a bare factory `<inline:N>` by
// its 1-based position among the rest; a named entry is `<inline:name>`; only a named entry can be hidden or replaceable. Probed with Pi 1.1.0's
// DefaultResourceLoader over [builtin zzz, bare, named, bare]: ["builtin:zzz","<inline:1>","<inline:named>","<inline:3>"].
// mutation-checked: counting the built-in entries in the position, or letting a bare factory be hidden, fails.
func TestInlineExtensionBareFactoriesAreNamedByPosition(t *testing.T) {
	_, cwd, agentDir := resourceExtensionFixture(t)
	result := loadProductionExtensionSetIn(t, cwd, agentDir, []string{"-e", "builtin:zzz"},
		extension.NamedInlineExtension{Name: "zzz", Builtin: true, Factory: commandFactory("", "", nil)},
		extension.ExtensionFactory(commandFactory("first", "bare", nil)),
		extension.NamedInlineExtension{Name: "named", Hidden: true, Factory: commandFactory("named", "named", nil)},
		extension.ExtensionFactory(commandFactory("third", "bare", nil)),
	)
	requirePaths(t, result.paths(), append(append([]string{"builtin:zzz"}, builtinPaths()...), "<inline:1>", "<inline:named>", "<inline:3>"))
	inline := map[string]extension.Extension{}
	for _, ext := range result.Extensions {
		inline[ext.Path] = ext
	}
	if inline["<inline:1>"].Hidden || inline["<inline:1>"].Replaceable || !inline["<inline:named>"].Hidden {
		t.Fatalf("hidden/replaceable: bare %+v named %+v", inline["<inline:1>"], inline["<inline:named>"])
	}
}
