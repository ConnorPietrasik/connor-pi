package cli

// pi: packages/coding-agent/src/cli/credential-print.ts
// pi: packages/coding-agent/src/main.ts

// Ports upstream packages/coding-agent/test/credential-print.test.ts and adds
// command-level coverage for output form, exit codes, and secret exposure.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func resolvePrint(t *testing.T, runtime *codingagent.RequestAuthRuntime, kind AuthCommandKind, args ...string) (string, error) {
	t.Helper()
	return ResolveCredentialForPrint(context.Background(), parseArgs(args), args, runtime, kind, nil)
}

// misspelledCredentialsFlag is the upstream test's deliberately misspelled option.
const misspelledCredentialsFlag = "credentails"

func TestCredentialPrintReportsUnknownAuthOptionsLikePackageCommands(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := runAuthCommandWith([]string{"auth", "check", "--provider", "openai-codex", "--" + misspelledCredentialsFlag}, authRunEnv{ctx: t.Context(), stdout: &stdout, stderr: &stderr, agentDir: t.TempDir()})
	if !strings.Contains(stderr.String(), `Unknown option --`+misspelledCredentialsFlag+` for "auth check".`) {
		t.Fatalf("stderr = %q", stderr.String())
	}
	if !strings.Contains(stderr.String(), `Use "pig --help" or "pig auth check --provider <provider> [--json] [--credentials] [--no-refresh]".`) {
		t.Fatalf("stderr = %q", stderr.String())
	}
	if code != 1 || stdout.Len() != 0 {
		t.Fatalf("code = %d, stdout = %q", code, stdout.String())
	}
}

func isAuthCommandError(err error) bool {
	_, ok := errors.AsType[*AuthCommandError](err)
	return ok
}

func TestParseAuthCommandMinExpiryUnits(t *testing.T) {
	cases := map[string]float64{"250ms": 250, "45s": 45_000, "30m": 1_800_000, "1h": 3_600_000, "2H": 7_200_000, "5M": 18_000_000}
	for value, want := range cases {
		command, err := ParseAuthCommand([]string{"auth", "print-bearer-token", "--min-expiry", value})
		if err != nil || command.MinExpiryMs == nil || *command.MinExpiryMs != want {
			t.Fatalf("--min-expiry %s = %+v, %v; want %g", value, command, err, want)
		}
	}
	for _, value := range []string{"", "30", "1d", "-5m", "1.5h"} {
		args := []string{"auth", "print-bearer-token", "--min-expiry"}
		if value != "" {
			args = append(args, value)
		}
		if _, err := ParseAuthCommand(args); err == nil || err.Error() != "--min-expiry must use a duration such as 30m or 1h" {
			t.Fatalf("--min-expiry %q error = %v", value, err)
		}
	}
	if _, err := ParseAuthCommand([]string{"auth", "print-api-key", "--json"}); err == nil || err.Error() != "--json is only supported by auth check" {
		t.Fatalf("--json on print-api-key = %v", err)
	}
	if _, err := ParseAuthCommand([]string{"auth"}); err == nil ||
		err.Error() != `Unknown auth command "". Use "pig auth login", "pig auth logout", "pig auth print-api-key", "pig auth print-bearer-token", or "pig auth check".` {
		t.Fatalf("bare auth parse = %v", err)
	}
}

func TestGetAuthCredentialExtractsOnlyBearerTokens(t *testing.T) {
	cases := []struct {
		name string
		auth *ai.AuthResult
		want string
	}{
		{"nil", nil, ""},
		{"api key wins", &ai.AuthResult{Auth: ai.ModelAuth{APIKey: "key", Headers: ai.ProviderHeaders{"Authorization": new("Bearer tok")}}}, "key"},
		{"bearer header", &ai.AuthResult{Auth: ai.ModelAuth{Headers: ai.ProviderHeaders{"authorization": new("bearer  tok")}}}, "tok"},
		{"basic header", &ai.AuthResult{Auth: ai.ModelAuth{Headers: ai.ProviderHeaders{"Authorization": new("Basic abc")}}}, ""},
		{"deleted header", &ai.AuthResult{Auth: ai.ModelAuth{Headers: ai.ProviderHeaders{"Authorization": nil}}}, ""},
		{"multi-line value", &ai.AuthResult{Auth: ai.ModelAuth{Headers: ai.ProviderHeaders{"Authorization": new("Bearer a\nb")}}}, ""},
		{"other header", &ai.AuthResult{Auth: ai.ModelAuth{Headers: ai.ProviderHeaders{"cf-aig-authorization": new("Bearer cf")}}}, ""},
	}
	for _, tc := range cases {
		if got := GetAuthCredential(tc.auth); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func writeAuthJSON(t *testing.T, agentDir string, content map[string]ai.Credential) {
	t.Helper()
	data, err := json.Marshal(content)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agentDir, "auth.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func runAuthForTest(t *testing.T, agentDir string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := runAuthCommandWith(append([]string{"auth"}, args...), authRunEnv{ctx: t.Context(), stdout: &stdout, stderr: &stderr, agentDir: agentDir})
	return code, stdout.String(), stderr.String()
}

func TestAuthCheckWithModelsJSONProvider(t *testing.T) {
	isolateAuthEnv(t)
	t.Setenv("PIG_TEST_CUSTOM_KEY", "custom-secret")
	agentDir := t.TempDir()
	models := `{"providers":{"custom":{"baseUrl":"https://example.test/v1","apiKey":"$PIG_TEST_CUSTOM_KEY","api":"openai-completions","models":[{"id":"custom-model"}]}}}`
	if err := os.WriteFile(filepath.Join(agentDir, "models.json"), []byte(models), 0o600); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runAuthForTest(t, agentDir, "check", "--model", "custom/custom-model", "--json")
	if code != 0 || stdout != `{"status":"ready","provider":"custom","authType":"api_key"}`+"\n" {
		t.Fatalf("check custom = %d %q %q", code, stdout, stderr)
	}
	code, stdout, stderr = runAuthForTest(t, agentDir, "print-api-key", "--provider", "custom")
	if code != 0 || stdout != "custom-secret\n" {
		t.Fatalf("print custom = %d %q %q", code, stdout, stderr)
	}

	if err := os.WriteFile(filepath.Join(agentDir, "models.json"), []byte(`{"providers":{`), 0o600); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ = runAuthForTest(t, agentDir, "check", "--provider", "openai")
	if code != 2 || stdout != "invalid\n" {
		t.Fatalf("check with broken models.json = %d %q", code, stdout)
	}
}

func TestParseAuthCommandLargeMinimumExpiry(t *testing.T) {
	for _, value := range []string{"9223372036854775807h", "9223372036854775808ms", strings.Repeat("9", 400) + "h"} {
		command, err := ParseAuthCommand([]string{"auth", "print-bearer-token", "--min-expiry", value})
		if err != nil || command.MinExpiryMs == nil || float64(*command.MinExpiryMs) < 9e18 {
			t.Fatalf("large upstream duration %s overflowed or was rejected: %+v, %v", value, command, err)
		}
	}
}
