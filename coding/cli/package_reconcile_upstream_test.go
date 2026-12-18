package cli

import (
	"os/exec"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/packagemanager"
)

// .upstream/v0.87.1/packages/coding-agent/test/package-manager.test.ts:2653
func TestPackageCapturedCommandWaitsForStreamClosureUpstream(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	// IPC disconnect occurs after the parent exits, so stdout must remain open until the child emits its data. No scheduling delay orders these events. On Windows, libuv puts every child that is not detached in a job object that kills it when the parent exits, so the child is detached to outlive the parent on every platform.
	script := `const {spawn}=require('node:child_process'); spawn(process.execPath,['-e','process.on("disconnect",()=>process.stdout.write("abc123\\n"))'],{stdio:['ignore',process.stdout,'ignore','ipc'],detached:true}); process.exit(0);`
	got, err := packagemanager.RunCmdInDir(t.TempDir(), node, "-e", script)
	if err != nil || got != "abc123" {
		t.Fatalf("capture=%q error=%v", got, err)
	}
}
