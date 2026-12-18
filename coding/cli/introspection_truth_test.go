package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/piglet"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/codingagent/tools"
)

// introspectionFixture is a user config root with one ambient skill and a project that holds an extension, a skill, a prompt, a
// theme and settings, as the self-inspection review built it.
type introspectionFixture struct {
	root, agentDir, cwd string
}

func mustMkdirAll(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func (f introspectionFixture) setTrust(t *testing.T, trusted bool) {
	t.Helper()
	if err := codingagent.NewProjectTrustStore(f.agentDir).Set(f.cwd, &trusted); err != nil {
		t.Fatal(err)
	}
}

func TestReportProjectTrustNamesTheDeciding(t *testing.T) {
	for _, tc := range []struct {
		name       string
		project    bool
		saved      *bool
		global     string
		wantState  string
		wantReason string
	}{
		{"nothing to trust", false, nil, "", projectTrustNotRequired, "no settings or resources"},
		// Pi 31ade0e0 (#10947): a saved Do not trust decision beats auto-trust for a project without trust-requiring resources.
		{"nothing to trust, saved untrusted", false, new(false), "always", projectTrustUntrusted, "saved decision"},
		{"nothing to trust, saved trusted", false, new(true), "never", projectTrustTrusted, "saved decision"},
		{"saved trusted", true, new(true), "never", projectTrustTrusted, "saved decision"},
		{"saved untrusted beats always", true, new(false), "always", projectTrustUntrusted, "saved decision"},
		{"default always", true, nil, "always", projectTrustTrusted, "defaultProjectTrust is always"},
		{"default never", true, nil, "never", projectTrustUntrusted, "defaultProjectTrust is never"},
		{"ask without a prompt", true, nil, "", projectTrustUntrusted, "treat the project as untrusted"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			agentDir, cwd := filepath.Join(root, "agent"), filepath.Join(root, "workspace")
			t.Setenv("HOME", root)
			mustMkdirAll(t, cwd)
			mustMkdirAll(t, agentDir)
			if tc.project {
				writeResourceFixture(t, filepath.Join(cwd, ".pig", "skills", "s", "SKILL.md"), "---\nname: s\ndescription: d\n---\n")
			}
			if tc.saved != nil {
				if err := codingagent.NewProjectTrustStore(agentDir).Set(cwd, tc.saved); err != nil {
					t.Fatal(err)
				}
			}
			if tc.global != "" {
				writeResourceFixture(t, filepath.Join(agentDir, "settings.json"), `{"defaultProjectTrust":"`+tc.global+`"}`)
			}
			got := reportProjectTrust(cwd, agentDir)
			if got.State != tc.wantState || !strings.Contains(got.Reason, tc.wantReason) {
				t.Fatalf("report = %#v, want %s / %q", got, tc.wantState, tc.wantReason)
			}
		})
	}
}

// Bug 4: the session exports its Piglet to the processes its tools start.
func TestExportActivePigletSourceReachesToolProcesses(t *testing.T) {
	toolEnv := func() string {
		for _, kv := range tools.GetShellEnv("") {
			if value, ok := strings.CutPrefix(kv, piglet.ActiveSourceEnv+"="); ok {
				return value
			}
		}
		return ""
	}
	file := &piglet.Piglet{Name: "reviewer"}
	exportActivePigletSource(file, false)
	if got := toolEnv(); got != "reviewer" {
		t.Fatalf("a Piglet without a source file exports its name, got %q", got)
	}
	exportActivePigletSource(nil, false)
	if got := toolEnv(); got != "" {
		t.Fatalf("no active Piglet must clear a value inherited from a parent session, got %q", got)
	}
	exportActivePigletSource(file, true)
	if got := toolEnv(); got != "reviewer" {
		t.Fatalf("a Piglet Binary exports its name, got %q", got)
	}
}

const benchModelsJSON = `{"providers":{"bench":{"baseUrl":"http://127.0.0.1:1/v1","api":"openai-completions","apiKey":"synthetic-test-key","models":[` +
	`{"id":"bench-1","name":"Bench 1","reasoning":false,"input":["text"],"contextWindow":128000,"maxTokens":1024,"cost":{"input":0,"output":0,"cacheRead":0,"cacheWrite":0}},` +
	`{"id":"bench-2","name":"Bench 2","reasoning":false,"input":["text"],"contextWindow":128000,"maxTokens":1024,"cost":{"input":0,"output":0,"cacheRead":0,"cacheWrite":0}}]}}}`

// runtime.Caller reports the trimpath name, not the source directory.
var packageDirectory = func() string {
	directory, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	return directory
}()
