package mcpext_test

// pi: packages/coding-agent/src/extensions/mcp/cli.ts

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/mcpext"
)

// `pig mcp` cases that mcp-command.test.ts does not run: the help text and argument errors. Every expected text below was also produced by upstream 0.99.1's `pi mcp` for the same input (compared with PiG's identity substituted), except where a case says otherwise.

func TestMcpCommandHelpIsPisHelpWithPiGsIdentity(t *testing.T) {
	// cli.ts:31-70, HELP; testdata/mcp_help.txt is `pi mcp --help` of Pi 148622bc6 (the --timeout line) with `pi` → `pig` and `.pi` → `.pig`.
	golden, err := os.ReadFile(filepath.Join("testdata", "mcp_help.txt"))
	if err != nil {
		t.Fatal(err)
	}
	want := strings.TrimSuffix(string(golden), "\n")
	for _, args := range [][]string{nil, {"help"}, {"--help"}, {"-h"}, {"list", "--help"}, {"add", "x", "-h"}, {"frobnicate", "--help"}} {
		if result := runMcp(t, args, nil, ""); result.exitCode != 0 || result.output != want {
			t.Errorf("mcp %v = %d, want the help text:\n%s", args, result.exitCode, result.output)
		}
	}
}

func TestMcpCommandStylesHelpAndHintsLikeChalk(t *testing.T) {
	// cli.ts:31 chalk.bold("Usage:"), :72 chalk.dim(HELP_HINT).
	var output []string
	add := func(line string) { output = append(output, line) }
	options := mcpext.McpCommandOptions{Cwd: t.TempDir(), AgentDir: t.TempDir(), Color: true, Log: add, Error: add}
	if code := mcpext.RunMcpCommand(context.Background(), []string{"--help"}, options); code != 0 || !strings.HasPrefix(output[0], "\x1b[1mUsage:\x1b[22m\n  pig mcp add") {
		t.Fatalf("help = %d %q", code, output)
	}
	output = nil
	if code := mcpext.RunMcpCommand(context.Background(), []string{"frobnicate"}, options); code != 1 || output[0] != "Unknown mcp command \"frobnicate\".\n\x1b[2mUse \"pig mcp --help\" for usage.\x1b[22m" {
		t.Fatalf("unknown command = %d %q", code, output)
	}
}

func TestMcpCommandReportsArgumentErrors(t *testing.T) {
	const hint = `Use "pig mcp --help" for usage.`
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"frobnicate"}, "Unknown mcp command \"frobnicate\".\n" + hint},
		{[]string{"list", "extra"}, "Usage: pig mcp list [--json]\n" + hint},
		{[]string{"list", "--bogus"}, "Unknown option --bogus.\n" + hint},
		{[]string{"list", "-l"}, "Unknown option -l.\n" + hint},
		{[]string{"remove"}, "Usage: pig mcp remove <server> [-l]\n" + hint},
		{[]string{"remove", "x", "y"}, "Usage: pig mcp remove <server> [-l]\n" + hint},
		{[]string{"add"}, "Usage: pig mcp add <server> [options] (--url <url> | -- <command> [args...])\n" + hint},
		{[]string{"add", "x", "--url"}, "--url needs a value."},
		{[]string{"add", "x", "--bogus", "--", "c"}, "Unknown option --bogus.\n" + hint},
		{[]string{"add", "x", "--env", "NOVALUE", "--", "c"}, `--env expects KEY=VALUE, got "NOVALUE".`},
		{[]string{"add", "x", "--header", "=v", "--url", "https://example.com"}, `--header expects KEY=VALUE, got "=v".`},
		{[]string{"add", "x", "--header", "A=1", "--", "c"}, "--header only applies to HTTP servers (--url)."},
		{[]string{"add", "x", "--env", "A=1", "--url", "https://example.com"}, "--env only applies to stdio servers."},
		{[]string{"add", "x", "--url", "ftp://example.com"}, `server "x": url must be an http or https URL`},
		{[]string{"add", "x", "--exposure", "loud", "--", "c"}, `server "x": exposure must be one of "deferred", "direct", "hidden"`},
	}
	for _, c := range cases {
		if result := runMcp(t, c.args, nil, ""); result.exitCode != 1 || result.output != c.want {
			t.Errorf("mcp %v = %d %q, want 1 %q", c.args, result.exitCode, result.output, c.want)
		}
	}
}

func TestMcpCommandListsAnEmptyConfigurationAndKeepsTheOptionOrder(t *testing.T) {
	empty := runMcp(t, []string{"list"}, nil, "")
	if empty.exitCode != 0 || empty.output != "No MCP servers configured. Add them to "+filepath.Join(empty.agentDir, "mcp.json")+" or .pig/mcp.json." {
		t.Fatalf("empty list = %d %q", empty.exitCode, empty.output)
	}
	emptyJSON := runMcp(t, []string{"list", "--json"}, nil, "")
	if emptyJSON.exitCode != 0 || emptyJSON.output != "{\n  \"servers\": [],\n  \"errors\": []\n}" {
		t.Fatalf("empty list --json = %d %q", emptyJSON.exitCode, emptyJSON.output)
	}
	// The report's members, in upstream's order, with the overrides of a server whose exposure differs from its tools'.
	server := strings.TrimSuffix(fixtureServer(), "}") + `,"exposure":"direct","toolExposure":{"echo":"deferred"}}`
	result := runMcp(t, []string{"list", "--json"}, []serverEntry{{"ov", server}}, "")
	var document struct {
		Servers []json.RawMessage `json:"servers"`
	}
	if err := json.Unmarshal([]byte(result.output), &document); err != nil || len(document.Servers) != 1 {
		t.Fatalf("%v\n%s", err, result.output)
	}
	var members []string
	decoder := json.NewDecoder(strings.NewReader(string(document.Servers[0])))
	if _, err := decoder.Token(); err != nil {
		t.Fatal(err)
	}
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			t.Fatal(err)
		}
		members = append(members, key.(string))
		var skip json.RawMessage
		if err := decoder.Decode(&skip); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := strings.Join(members, " "), "name scope source enabled exposure transport state tools toolExposure"; got != want {
		t.Fatalf("members = %q, want %q", got, want)
	}
	text := runMcp(t, []string{"list"}, []serverEntry{{"ov", server}}, "")
	mustContain(t, text.output, "ov: connected, 1 tool (direct, global)\n")
	mustContain(t, text.output, "  tools: echo [deferred]")
}

// An untrusted project's `mcp.json` is ignored with a note (cli.ts:196-200), and a trusted one is read.
func TestMcpCommandReadsProjectServersOnlyWhenTheProjectIsTrusted(t *testing.T) {
	agentDir := t.TempDir()
	projectConfig := filepath.Join(agentDir, ".pig", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(projectConfig), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(projectConfig, []byte(`{"mcpServers":{"local":{"command":"x","enabled":false}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(trusted func(string) (bool, error), args ...string) (int, string) {
		var output []string
		add := func(line string) { output = append(output, line) }
		code := mcpext.RunMcpCommand(context.Background(), args, mcpext.McpCommandOptions{
			Cwd: agentDir, AgentDir: agentDir, IsProjectTrusted: trusted, Log: add, Error: add,
		})
		return code, strings.Join(output, "\n")
	}
	code, output := run(nil, "list")
	if want := projectConfig + " is ignored because the project is not trusted. Start pig in the project to trust it."; code != 0 || output != "No MCP servers configured. Add them to "+filepath.Join(agentDir, "mcp.json")+" or .pig/mcp.json.\n"+want {
		t.Fatalf("untrusted list = %d %q", code, output)
	}
	code, output = run(func(string) (bool, error) { return true, nil }, "list")
	if code != 0 || !strings.HasPrefix(output, "local: disabled (deferred, project)\n  x") {
		t.Fatalf("trusted list = %d %q", code, output)
	}
	code, output = run(func(string) (bool, error) { return false, os.ErrPermission }, "list")
	if code != 1 || output != os.ErrPermission.Error() {
		t.Fatalf("trust store failure = %d %q", code, output)
	}
}

func TestMcpCommandListConnectsToTheServersConcurrently(t *testing.T) {
	rendezvous := t.TempDir()
	entry := func(name string) serverEntry {
		return serverEntry{name, fmt.Sprintf(`{"command":%q,"args":["-test.run=^$"],"timeout":30,"env":{%q:"stdio-server","MCP_TEST_RENDEZVOUS":%q,"GORACE":"atexit_sleep_ms=0"}}`,
			os.Args[0], fixtureEnv, rendezvous+":3")}
	}
	result := runMcp(t, []string{"list"}, []serverEntry{entry("a"), entry("b"), entry("c")}, "")
	if result.exitCode != 0 {
		t.Fatalf("exit code = %d\n%s", result.exitCode, result.output)
	}
	for _, name := range []string{"a", "b", "c"} {
		mustContain(t, result.output, name+": connected, 1 tool (deferred, global)")
	}
	if strings.Index(result.output, "a: connected") > strings.Index(result.output, "b: connected") || strings.Index(result.output, "b: connected") > strings.Index(result.output, "c: connected") {
		t.Fatalf("the servers are not reported in configuration order:\n%s", result.output)
	}
}

// bearerMcpServer is an MCP server over streamable HTTP that accepts only
// "Bearer tok": a 401 without it, initialize and tools/list with it.
func bearerMcpServer(t *testing.T) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		data, _ := io.ReadAll(r.Body)
		var message map[string]any
		_ = json.Unmarshal(data, &message)
		id, hasID := message["id"]
		if !hasID {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		var result map[string]any
		switch message["method"] {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "session-1")
			result = map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]any{"name": "bearer-fixture", "version": "1.0.0"}}
		case "tools/list":
			result = map[string]any{"tools": []any{map[string]any{"name": "echo", "inputSchema": map[string]any{"type": "object"}}}}
		default:
			result = map[string]any{}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
	}))
	t.Cleanup(server.Close)
	return server.URL + "/mcp"
}

func TestMcpCommandSendsTheTokenOfTheProviderNamedByAuthProvider(t *testing.T) {
	agentDir := t.TempDir()
	content := `{"mcpServers":{"radius":{"url":"` + bearerMcpServer(t) + `","auth":{"provider":"radius"}}}}`
	if err := os.WriteFile(filepath.Join(agentDir, "mcp.json"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(providerToken func(context.Context, string) string, args ...string) (int, string) {
		var mu sync.Mutex
		var output []string
		add := func(line string) {
			mu.Lock()
			output = append(output, line)
			mu.Unlock()
		}
		code := mcpext.RunMcpCommand(context.Background(), args, mcpext.McpCommandOptions{Cwd: agentDir, AgentDir: agentDir, AppName: "pi", ConfigDirName: ".pi", ProviderToken: providerToken, Log: add, Error: add})
		mu.Lock()
		defer mu.Unlock()
		return code, strings.Join(output, "\n")
	}
	var mu sync.Mutex
	var requested []string
	code, output := run(func(_ context.Context, provider string) string {
		mu.Lock()
		requested = append(requested, provider)
		mu.Unlock()
		return "tok"
	}, "list")
	if code != 0 || !strings.Contains(output, "radius: connected, 1 tool") || !slices.Contains(requested, "radius") {
		t.Fatalf("signed in list = %d %q (requested %v)", code, output, requested)
	}

	// Without the provider's credentials the hint names the provider needing an API key.
	code, output = run(func(context.Context, string) string { return "" }, "list")
	if code != 1 || !strings.Contains(output, "radius: needs sign-in (deferred, global)") || !strings.Contains(output, "  API key needed for: radius in pi") {
		t.Fatalf("signed out list = %d %q", code, output)
	}
	if code, output := run(nil, "list", "--json"); code != 1 || !strings.Contains(output, `"authProvider": "radius"`) {
		t.Fatalf("list --json = %d %q", code, output)
	}
}
