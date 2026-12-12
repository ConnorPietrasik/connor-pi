//go:build !pig_strip_node_extensions

package subprocess

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testenv"
)

// The real shared cell catches the factory rejection and then admits the survivor; it must not leave the failed API usable through a retained reference.
func TestFailedFactoryCapturedAPIThroughNodeCell(t *testing.T) {
	nodeCellRequireNode(t)
	root := findModuleRoot(t)
	fixtures := filepath.Join(root, "test/parity/scenarios/extensions-runtime/testdata/factory-failure")
	failed := filepath.Join(fixtures, "failing.mjs")
	host := NewHost(t.TempDir())
	t.Cleanup(func() { host.Shutdown("test done") })
	loaded, failures := host.LoadAll(t.Context(), []ExtConfig{
		{Name: "failing", Source: failed, Enabled: true},
		{Name: "survivor", Source: filepath.Join(fixtures, "survivor.mjs"), Enabled: true},
	})
	if len(failures) != 1 || len(loaded) != 1 || loaded[0].Name != "survivor" {
		t.Fatalf("loaded=%v failures=%v", loaded, failures)
	}
	failure, ok := errors.AsType[*FactoryLoadError](failures[0])
	if !ok || failure.Message != "Failed to load extension: factory failed" {
		t.Fatalf("failure=%v", failures[0])
	}
	var report struct {
		FlagDuringLoad bool `json:"flagDuringLoad"`
		EventCalls     int  `json:"eventCalls"`
		SurvivorEvents int  `json:"survivorEvents"`
		LateEventCalls int  `json:"lateEventCalls"`
		Results        []struct {
			Method       string  `json:"method"`
			Asynchronous bool    `json:"asynchronous"`
			Error        *string `json:"error"`
		} `json:"results"`
	}
	description := loaded[0].Commands["factory-failure-report"].Description
	if err := json.Unmarshal([]byte(description), &report); err != nil {
		t.Fatal(err)
	}
	if !report.FlagDuringLoad || report.EventCalls != 0 || report.SurvivorEvents != 2 || report.LateEventCalls != 0 || len(report.Results) == 0 {
		t.Fatalf("failed factory state: %s", description)
	}
	want := "Extension \"" + failed + "\" failed to load and its API is no longer active."
	for _, result := range report.Results {
		got := "<nil>"
		if result.Error != nil {
			got = *result.Error
		}
		if result.Asynchronous || got != want {
			t.Errorf("%s: asynchronous=%v error=%q; want synchronous %q", result.Method, result.Asynchronous, got, want)
		}
	}
}

func BenchmarkFailedFactoryAPIThroughNodeCell(b *testing.B) {
	nodeCellRequireNode(b)
	testenv.PathOf(b, "node")
	fixtures := filepath.Join(findModuleRoot(b), "test/parity/scenarios/extensions-runtime/testdata/factory-failure")
	root, cache := b.TempDir(), b.TempDir()
	configs := []ExtConfig{
		{Name: "failing", Source: filepath.Join(fixtures, "failing.mjs"), Enabled: true},
		{Name: "survivor", Source: filepath.Join(fixtures, "survivor.mjs"), Enabled: true},
	}
	run := func() {
		host := NewHostWithConfigRoot(root, cache)
		loaded, failures := host.LoadAll(b.Context(), configs)
		host.Shutdown("benchmark complete")
		if len(failures) != 1 || len(loaded) != 1 || loaded[0].Name != "survivor" {
			b.Fatalf("loaded=%v failures=%v", loaded, failures)
		}
	}
	run()
	b.ReportAllocs()
	for b.Loop() {
		run()
	}
}
