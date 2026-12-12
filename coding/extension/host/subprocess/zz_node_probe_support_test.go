//go:build !pig_strip_node_extensions

package subprocess

import (
	"context"
	"testing"
	"time"
)

func loadNodeCommandDescription(t *testing.T, h *Host, entry, isolation, command string) string {
	t.Helper()
	nodeCellRequireNode(t)
	t.Cleanup(func() { h.Shutdown("test done") })
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	loaded, errs := h.LoadAll(ctx, []ExtConfig{{Name: "probe", Source: entry, Enabled: true, Isolation: isolation}})
	if len(errs) != 0 {
		t.Fatalf("LoadAll errs = %v, want none", errs)
	}
	if len(loaded) != 1 {
		t.Fatalf("loaded %d extensions, want 1", len(loaded))
	}
	cmd, ok := loaded[0].Commands[command]
	if !ok {
		t.Fatalf("extension did not register /%s", command)
	}
	return cmd.Description
}
