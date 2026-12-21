package cli

import (
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// assertStripBuildOmits checks that stock cmd/pig links pkg and a build with the feature's tag does not.
func assertStripBuildOmits(t *testing.T, feature, pkg string) {
	t.Helper()
	tag := pigstrip.Tag(feature)
	if !slices.Contains(goListCmdPig(t, "", "-deps"), pkg) {
		t.Errorf("the stock cmd/pig does not link %s", pkg)
	}
	if slices.Contains(goListCmdPig(t, tag, "-deps"), pkg) {
		t.Errorf("a %s build of cmd/pig links %s", tag, pkg)
	}
}

// A pig_strip_piglet_builder build compiles coding/cli's piglet_builder_command.go out, so it does not link
// coding/pigletbuild.

// A Piglet that strips the Piglet builder, at runtime or by compiling it out of its Binary, answers `pig piglet build`
// and `pig piglet publish` with the stripped message and exit 1. Stock runs the builder.

// This build carries no updater, so `pig update` of the binary refuses with the
// stripped message and exit 1.
func TestStripSelfUpdateRefusesUpdate(t *testing.T) {
	t.Setenv("PIG_HOME", t.TempDir())
	t.Setenv("PIG_UPDATE_URL", "")
	stdout, stderr, code := captureStdoutStderr(t, func() int { return runSelfUpdate(false) })
	want := "pig: self-update is stripped from this Piglet (strip.features: self-update); update it through its Piglet distribution\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Fatalf("update: exit %d, stdout %q, stderr %q, want %q", code, stdout, stderr, want)
	}
}
