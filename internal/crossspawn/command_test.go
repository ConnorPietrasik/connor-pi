package crossspawn

import (
	"slices"
	"testing"
)

func TestCommandLeavesStartsAlone(t *testing.T) {
	cmd := Command(t.Context(), "", "/bin/sh", "-c", "true")
	if cmd.Path != "/bin/sh" || !slices.Equal(cmd.Args, []string{"/bin/sh", "-c", "true"}) {
		t.Fatalf("Path=%q Args=%q", cmd.Path, cmd.Args)
	}
}
