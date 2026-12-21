package subprocess

import (
	"encoding/json"
	"testing"
)

type retainedProbe struct {
	Calls int `json:"calls"`
	Pid   int `json:"pid"`
}

func retainedProbeOf(t *testing.T, h *Host, name string) retainedProbe {
	t.Helper()
	for _, ext := range h.Extensions() {
		if ext.Name != name {
			continue
		}
		result, err := ext.Tools["probe"].Definition.Execute(t.Context(), "probe-call", json.RawMessage(`{}`), nil)
		if err != nil {
			t.Fatalf("probe %s: %v", name, err)
		}
		var probe retainedProbe
		if err := json.Unmarshal([]byte(result.Text()), &probe); err != nil {
			t.Fatal(err)
		}
		return probe
	}
	t.Fatalf("extension %s is not loaded", name)
	return retainedProbe{}
}
