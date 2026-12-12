package main

// pi: packages/ai/catalog/README.md

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func catEvidenceRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.FromSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// The statistics block Pi's generator prints counts tool-capable models and reasoning-capable ones, then lists each provider; the
// counts must be those of the generated chat catalog.
func TestGeneratorPrintsModelStatistics(t *testing.T) {
	api := map[string]any{"chat-completions": map[string]any{"base_url": "https://example.test/zen/v1"}}
	reasoner := sourceModel("thinker", api)
	reasoner["capabilities"] = map[string]any{"tools": map[string]any{"supported": true}, "reasoning": map[string]any{"supported": true}}
	output := filepath.Join(t.TempDir(), "catalog")
	status, stdout, stderr := runGenerator(t, providerCatalog("opencode", sourceModel("a", api), sourceModel("b", api), reasoner), "--json-only", "--json-output", output)
	requireSuccess(t, status, stdout, stderr)
	var catalog map[string]map[string]struct {
		Reasoning bool `json:"reasoning"`
	}
	if err := json.Unmarshal(mustRead(t, filepath.Join(output, "models.json")), &catalog); err != nil {
		t.Fatal(err)
	}
	total, reasoning := 0, 0
	for _, models := range catalog {
		for _, model := range models {
			total++
			if model.Reasoning {
				reasoning++
			}
		}
	}
	if reasoning == 0 || reasoning == total {
		t.Fatalf("fixture needs both reasoning and plain models: %d of %d", reasoning, total)
	}
	want := "\nModel Statistics:\n  Total tool-capable models: " + strconv.Itoa(total) + "\n  Reasoning-capable models: " + strconv.Itoa(reasoning) + "\n"
	if !strings.Contains(stdout, want) {
		t.Errorf("stdout lacks %q:\n%s", want, stdout)
	}
	if !strings.Contains(stdout, "\n  opencode: 3 chat models, 0 image models, ") {
		t.Errorf("stdout lacks the opencode line:\n%s", stdout)
	}
}

// main.go dispatches between the two jobs: generation flags alone generate, -src alone emits the Go catalogs, and mixing them
// (or giving neither) is a usage error with status 2.
func TestGeneratorModeDispatchRejectsMixedAndMissingModes(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"neither", nil, "gen-models: -src is required\n"},
		{"src with strict", []string{"-src", "x.ts", "-strict"}, "gen-models: -strict, -data-only, -json-only, -json-output, -data-output, -record, -replay, -record-source and -replay-source generate catalog data and cannot be combined with -src\n"},
		{"src with data-output", []string{"-src", "x.ts", "-data-output", "d"}, "gen-models: -strict, -data-only, -json-only, -json-output, -data-output, -record, -replay, -record-source and -replay-source generate catalog data and cannot be combined with -src\n"},
		{"src with replay", []string{"-src", "x.ts", "-replay", "d"}, "gen-models: -strict, -data-only, -json-only, -json-output, -data-output, -record, -replay, -record-source and -replay-source generate catalog data and cannot be combined with -src\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, stdout, stderr := runGenerator(t, providerCatalog("opencode"), tc.args...)
			if status != 2 || stderr != tc.want {
				t.Errorf("status = %d, stderr = %q, want status 2 and %q\nstdout=%s", status, stderr, tc.want, stdout)
			}
		})
	}
}
