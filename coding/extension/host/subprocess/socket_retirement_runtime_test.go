//go:build !pig_strip_node_extensions

package subprocess

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"golang.org/x/mod/modfile"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
	"github.com/Pi-in-Go/PiG/internal/toolchain"
)

// retirementExtName is the name every fixture of the rows registers under, and so the name its socket path derives from.
const retirementExtName = "retire-probe"

// retirementGatesEnv names the directory the fixtures read their gates from: factory-hold (set by the test) makes a factory announce itself with factory-holding and wait until the file is gone, release-command (set by the test) ends the command the fixture holds after its reload, and reloaded and pinged are the markers the fixture writes.
const retirementGatesEnv = "PIG_RETIREMENT_GATES"

// retirementRow is one runtime in one mode: the config that loads its fixture, and the cell strategy the host must plan for it, so a packed row cannot silently run isolated or the reverse.
type retirementRow struct {
	name     string
	strategy CellStrategy
	config   func(t *testing.T) ExtConfig
}

func retirementFixtureSource(t *testing.T, runtimeDir, file string) string {
	t.Helper()
	source, err := os.ReadFile(filepath.Join("testdata", "socket-retirement", runtimeDir, file))
	if err != nil {
		t.Fatal(err)
	}
	return string(source)
}

func writeRetirementFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func retirementRustCargo(t *testing.T, dir, packageName string) {
	t.Helper()
	sdkRoot, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "extensions", "sdk-rs"))
	if err != nil {
		t.Fatal(err)
	}
	writeRetirementFile(t, dir, "Cargo.toml", fmt.Sprintf("[package]\nname = %q\nversion = \"0.0.0\"\nedition = \"2024\"\n\n[dependencies]\npig-sdk = { path = %q }\nserde_json = \"1\"\n", packageName, filepath.ToSlash(sdkRoot)))
}

func retirementNodeConfig(t *testing.T, isolation string) ExtConfig {
	t.Helper()
	skipWithoutNodeExtensions(t)
	requireTool(t, "node")
	dir := t.TempDir()
	writeRetirementFile(t, dir, "index.mjs", retirementFixtureSource(t, "node", "index.mjs"))
	return ExtConfig{Name: retirementExtName, Source: filepath.Join(dir, "index.mjs"), Enabled: true, Isolation: isolation, RuntimeKind: "subprocess", RuntimeLanguage: "node", EntrypointKind: "factory", SDKName: "pi-node"}
}

var retirementRows = []retirementRow{
	{"go/isolated", CellStrategyIsolated, func(t *testing.T) ExtConfig {
		dir := t.TempDir()
		const module = "example.com/retire/goisolated"
		source := strings.Replace(retirementFixtureSource(t, "go", "ext.go"), "package ext\n", "package main\n", 1) + "\nfunc main() {\n\tif err := Extension().Run(); err != nil {\n\t\tpanic(err)\n\t}\n}\n"
		writeRetirementFile(t, dir, "main.go", source)
		sdkRoot := filepath.Join(findModuleRoot(t), "extensions", "sdk")
		writeRetirementFile(t, dir, "go.mod", fmt.Sprintf("module %s\n\ngo 1.26\n\nrequire github.com/Pi-in-Go/PiG/extensions/sdk v0.0.0\n\nreplace github.com/Pi-in-Go/PiG/extensions/sdk => %s\n", module, modfile.AutoQuote(filepath.ToSlash(sdkRoot))))
		return ExtConfig{Name: retirementExtName, Source: dir, Enabled: true, Isolation: "isolated", RuntimeKind: "subprocess", RuntimeLanguage: "go", EntrypointKind: "standalone"}
	}},
	{"go/packed", CellStrategyPackedGo, func(t *testing.T) ExtConfig {
		dir := t.TempDir()
		const module = "example.com/retire/gopacked"
		writeRetirementFile(t, dir, "go.mod", fmt.Sprintf("module %s\n\ngo 1.26\n\nrequire github.com/Pi-in-Go/PiG/extensions/sdk v0.0.0\n", module))
		writeRetirementFile(t, dir, "ext.go", retirementFixtureSource(t, "go", "ext.go"))
		return packedFactoryConfig(retirementExtName, dir, module, "retire-go")
	}},
	{"node/isolated", CellStrategyIsolated, func(t *testing.T) ExtConfig { return retirementNodeConfig(t, "isolated") }},
	{"node/packed", CellStrategyPackedNode, func(t *testing.T) ExtConfig { return retirementNodeConfig(t, "") }},
	{"python/isolated", CellStrategyIsolated, func(t *testing.T) ExtConfig {
		requireTool(t, toolchain.PythonExecutable(runtime.GOOS, exec.LookPath))
		dir := t.TempDir()
		// A script run by path finds the SDK as the python-sdk-fixture does: its own sys.path entry.
		sdkRoot := filepath.Join(findModuleRoot(t), "extensions", "sdk-py")
		writeRetirementFile(t, dir, "retire_probe.py", fmt.Sprintf("import sys\n\nsys.path.insert(0, %q)\n\n", filepath.ToSlash(sdkRoot))+retirementFixtureSource(t, "python", "retire_probe.py"))
		return ExtConfig{Name: retirementExtName, Path: filepath.Join(dir, "retire_probe.py"), Enabled: true, RuntimeLanguage: "python"}
	}},
	{"python/packed", CellStrategyPackedPython, func(t *testing.T) ExtConfig {
		requireTool(t, toolchain.PythonExecutable(runtime.GOOS, exec.LookPath))
		dir := t.TempDir()
		writeRetirementFile(t, dir, "retire_probe.py", retirementFixtureSource(t, "python", "retire_probe.py"))
		return packedPythonFactoryConfig(retirementExtName, dir, "retire_probe", "retire-python")
	}},
	{"rust/isolated", CellStrategyIsolated, func(t *testing.T) ExtConfig {
		requireTool(t, "cargo")
		dir := t.TempDir()
		retirementRustCargo(t, dir, "retire_probe_rust_isolated")
		writeRetirementFile(t, dir, "src/main.rs", retirementFixtureSource(t, "rust", "lib.rs")+"\nfn main() {\n    if let Err(err) = new_extension().run() {\n        eprintln!(\"{err}\");\n        std::process::exit(1);\n    }\n}\n")
		return ExtConfig{Name: retirementExtName, Source: dir, Enabled: true, Isolation: "isolated", RuntimeKind: "subprocess", RuntimeLanguage: "rust", EntrypointKind: "standalone"}
	}},
	{"rust/packed", CellStrategyPackedRust, func(t *testing.T) ExtConfig {
		requireTool(t, "cargo")
		dir := t.TempDir()
		retirementRustCargo(t, dir, "retire_probe_rust_packed")
		writeRetirementFile(t, dir, "src/lib.rs", retirementFixtureSource(t, "rust", "lib.rs"))
		return packedRustFactoryConfig(retirementExtName, dir, "retire_probe_rust_packed", "retire-rust")
	}},
}

func touchRetirementGate(t *testing.T, gates, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(gates, name), nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

// awaitRetirementGate waits until the fixture has written the marker name, and fails at once when one of the calls the row has in flight returns first: none may, until the row releases it.
func awaitRetirementGate(t *testing.T, gates, name, what string, inFlight ...<-chan error) {
	t.Helper()
	deadline := time.Now().Add(testbudget.Wait(t))
	for {
		if _, err := os.Stat(filepath.Join(gates, name)); err == nil {
			return
		}
		for _, call := range inFlight {
			select {
			case err := <-call:
				t.Fatalf("a call returned (error %v) while the row waited for %s", err, what)
			default:
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func awaitRetirementCall(t *testing.T, call <-chan error, what string) error {
	t.Helper()
	select {
	case err := <-call:
		return err
	case <-time.After(testbudget.Wait(t)):
		t.Fatalf("timed out waiting for %s", what)
		return nil
	}
}
