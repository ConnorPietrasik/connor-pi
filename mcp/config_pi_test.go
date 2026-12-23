package mcp_test

import (
	"encoding/json"
	"testing"

	"github.com/Pi-in-Go/PiG/mcp"
)

// Ports packages/mcp/test/config.test.ts (Pi 76c040a2a). Entries are JSON text, as a configuration file holds them.

func errorOfEntry(name, raw string, options mcp.McpServerConfigOptions) string {
	result := mcp.ValidateMcpServerConfig(name, json.RawMessage(raw), options)
	return result.Error
}

func TestValidateMcpServerConfigAcceptsStdioAndHTTPEntriesAndKeepsThemAsGiven(t *testing.T) {
	stdio := `{"command":"npx","args":["-y","server"],"env":{"A":"1"},"cwd":"sub","enabled":false}`
	result := mcp.ValidateMcpServerConfig("files", json.RawMessage(stdio), mcp.McpServerConfigOptions{})
	if result.Kind != mcp.McpServerConfigStdio || string(result.Config) != stdio {
		t.Fatalf("result = %+v", result)
	}
	if kind := mcp.ValidateMcpServerConfig("files", json.RawMessage(`{"type":"stdio","command":"x"}`), mcp.McpServerConfigOptions{}).Kind; kind != mcp.McpServerConfigStdio {
		t.Fatalf("kind = %s", kind)
	}
	http := `{"url":"https://example.com/mcp","headers":{"Authorization":"Bearer token"},"timeout":30,"description":"Docs"}`
	result = mcp.ValidateMcpServerConfig("docs", json.RawMessage(http), mcp.McpServerConfigOptions{})
	if result.Kind != mcp.McpServerConfigHTTP || string(result.Config) != http {
		t.Fatalf("result = %+v", result)
	}
	for _, typ := range []string{"http", "streamable-http"} {
		raw := `{"type":"` + typ + `","url":"http://localhost:3000/mcp"}`
		if kind := mcp.ValidateMcpServerConfig("docs", json.RawMessage(raw), mcp.McpServerConfigOptions{}).Kind; kind != mcp.McpServerConfigHTTP {
			t.Fatalf("%s: kind = %s", typ, kind)
		}
	}
}

func TestValidateMcpServerConfigPicksTheTransportFromTypeURLAndCommand(t *testing.T) {
	kind := func(raw string) mcp.McpServerConfigKind {
		return mcp.ValidateMcpServerConfig("s", json.RawMessage(raw), mcp.McpServerConfigOptions{}).Kind
	}
	// With both, url wins unless the type says stdio.
	if kind(`{"url":"https://a.example","command":"x"}`) != mcp.McpServerConfigHTTP || kind(`{"type":"stdio","url":"https://a.example","command":"x"}`) != mcp.McpServerConfigStdio {
		t.Fatal("transport mismatch")
	}
	if got := errorOfEntry("s", `{"type":"http","command":"x"}`, mcp.McpServerConfigOptions{}); got != `server "s" needs either "command" (stdio) or "url" (streamable HTTP)` {
		t.Fatalf("error = %q", got)
	}
	if got := errorOfEntry("s", `{"type":"sse","url":"https://a.example/sse"}`, mcp.McpServerConfigOptions{}); got != `server "s": legacy SSE transport is not supported; use the streamable HTTP URL` {
		t.Fatalf("error = %q", got)
	}
}

func TestValidateMcpServerConfigReportsInvalidNamesAndFields(t *testing.T) {
	for _, tc := range []struct{ name, raw, want string }{
		{"bad name", `{"command":"x"}`, `invalid server name "bad name" (use letters, digits, "_" and "-")`},
		{"s", `"npx"`, `server "s" must be an object`},
		{"s", `[]`, `server "s" must be an object`},
		{"s", `{"command":"x","enabled":"yes"}`, `server "s": enabled must be a boolean`},
		{"s", `{"command":"x","description":1}`, `server "s": description must be a string`},
		{"s", `{"command":"x","timeout":0}`, `server "s": timeout must be a positive number of seconds`},
		{"s", `{"command":"x","args":"a b"}`, `server "s": args must be an array of strings`},
		{"s", `{"command":"x","env":{"A":1}}`, `server "s": env must map names to strings`},
		{"s", `{"command":"x","cwd":1}`, `server "s": cwd must be a string`},
		{"s", `{"url":"file:///x"}`, `server "s": url must be an http or https URL`},
		{"s", `{"url":"not a url"}`, `server "s": url must be an http or https URL`},
		{"s", `{"url":"https://a.example","headers":{"A":1}}`, `server "s": headers must map names to strings`},
		{"s", `{}`, `server "s" needs either "command" (stdio) or "url" (streamable HTTP)`},
	} {
		if got := errorOfEntry(tc.name, tc.raw, mcp.McpServerConfigOptions{}); got != tc.want {
			t.Errorf("%s %s: error = %q, want %q", tc.name, tc.raw, got, tc.want)
		}
	}
}


// An application's own fields, like p2's `shared` and `runOn`, checked on the result.
func validateAppConfig(name, raw string) string {
	result := mcp.ValidateMcpServerConfig(name, json.RawMessage(raw), mcp.McpServerConfigOptions{})
	if result.Kind == mcp.McpServerConfigInvalid {
		return result.Error
	}
	shared, hasShared := result.Fields["shared"]
	if hasShared && string(shared) != "true" && string(shared) != "false" {
		return `server "` + name + `": shared must be a boolean`
	}
	if _, hasRunOn := result.Fields["runOn"]; result.Kind == mcp.McpServerConfigHTTP && hasRunOn {
		return `server "` + name + `": runOn is for stdio`
	}
	if !hasShared {
		return string(result.Kind) + " shared=undefined"
	}
	return string(result.Kind) + " shared=" + string(shared)
}

func TestValidateMcpServerConfigRejectsOAuthBlocks(t *testing.T) {
	if got := errorOfEntry("s", `{"url":"https://a.example","oauth":{"clientId":"x"}}`, mcp.McpServerConfigOptions{}); got != `server "s": oauth is not supported: authenticate HTTP servers with headers or auth.provider` {
		t.Fatalf("error = %q", got)
	}
}

func TestValidateMcpServerConfigKeepsUnknownFieldsForTheCallerAfterTheSharedFieldsAreValid(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{`{"command":"x","shared":true,"runOn":"host"}`, "stdio shared=true"},
		{`{"url":"https://a.example","runOn":"host"}`, `server "s": runOn is for stdio`},
		{`{"command":"x","shared":1}`, `server "s": shared must be a boolean`},
		// The shared fields are reported first.
		{`{"command":"x","shared":1,"enabled":"no"}`, `server "s": enabled must be a boolean`},
	} {
		if got := validateAppConfig("s", tc.raw); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.raw, got, tc.want)
		}
	}
}

type entryFields map[string]bool

func (e entryFields) Has(key string) bool { return e[key] }

func TestIsMcpServerOverrideIsTrueForEntriesWithoutCommandURLOrType(t *testing.T) {
	for _, tc := range []struct {
		entry entryFields
		want  bool
	}{
		{entryFields{"enabled": true}, true}, {entryFields{}, true}, {entryFields{"command": true}, false}, {entryFields{"url": true}, false},
		{entryFields{"type": true, "enabled": true}, false},
	} {
		if got := mcp.IsMcpServerOverride(tc.entry); got != tc.want {
			t.Errorf("%v: %v", tc.entry, got)
		}
	}
}
