package cli

import (
	"os/exec"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/packagemanager"
)

// .upstream/v0.87.1/packages/coding-agent/test/package-manager.test.ts:686
func TestPackageCommandPreservesSpacedArgvUpstream(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	const value = `C:\Users\A B\.pi\npm`
	got, err := packagemanager.RunCmd(node, "-e", "console.log(process.argv[1])", value)
	if err != nil || got != value {
		t.Fatalf("output=%q err=%v", got, err)
	}
}
