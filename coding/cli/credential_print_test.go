package cli

// pi: packages/coding-agent/src/cli/credential-print.ts
// pi: packages/coding-agent/src/main.ts

// Ports upstream packages/coding-agent/test/credential-print.test.ts and adds
// command-level coverage for output form, exit codes, and secret exposure.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

// misspelledCredentialsFlag is the upstream test's deliberately misspelled option.
const misspelledCredentialsFlag = "credentails"

func TestCredentialPrintReportsUnknownAuthOptionsLikePackageCommands(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := runAuthCommandWith([]string{"auth", "check", "--provider", "openai-codex", "--" + misspelledCredentialsFlag}, authRunEnv{ctx: t.Context(), stdout: &stdout, stderr: &stderr, agentDir: t.TempDir()})
	if !strings.Contains(stderr.String(), `Unknown option --`+misspelledCredentialsFlag+` for "auth check".`) {
		t.Fatalf("stderr = %q", stderr.String())
	}
	if !strings.Contains(stderr.String(), `Use "pig --help" or "pig auth check --provider <provider> [--json] [--credentials]".`) {
		t.Fatalf("stderr = %q", stderr.String())
	}
	if code != 1 || stdout.Len() != 0 {
		t.Fatalf("code = %d, stdout = %q", code, stdout.String())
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

