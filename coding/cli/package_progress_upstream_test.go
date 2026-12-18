package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/source"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/packagemanager"
)

// packages/coding-agent/test/package-manager.test.ts:1202,1217 require a start event and an error event before installation rejects.
func TestPackageInstallFailureProgressUpstream(t *testing.T) {
	for _, tc := range []struct{ name, input, failure string }{
		{"should emit progress events on install attempt", "npm:nonexistent-package@1.0.0", "simulated npm install failure"},
		{"should recognize github URLs without git: prefix", "https://github.com/nonexistent/repo", "simulated git clone failure"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// A failing real child replaces Pi's rejected runCommand mock. The diagnostic remains on stderr; the rejection is the real command exit error.
			f := newPackageProcessFixture(t, `throw new Error('`+tc.failure+`');`)
			var events []packagemanager.ProgressEvent
			var installErr error
			stderr := captureStderr(t, func() {
				installErr = packagemanager.InstallPackageArtifacts(f.cwd, f.settings.AgentDir(), f.settings, codingagent.PackageSource{Source: tc.input}, false, func(event packagemanager.ProgressEvent) {
					if event.Type == "start" && len(f.calls(t)) != 0 {
						t.Error("start reported after child execution")
					}
					events = append(events, event)
				})
			})
			if installErr == nil || !strings.Contains(stderr, tc.failure) {
				t.Fatalf("installation error=%v stderr=%q", installErr, stderr)
			}
			want := []packagemanager.ProgressEvent{
				{Type: "start", Action: "install", Source: tc.input, Message: new("Installing " + tc.input + "...")},
				{Type: "error", Action: "install", Source: tc.input, Message: new(installErr.Error())},
			}
			if !reflect.DeepEqual(events, want) {
				t.Fatalf("progress=%+v, want %+v before return", events, want)
			}
			if strings.HasPrefix(tc.input, "https:") {
				requirePackageProcessCall(t, f.calls(t), "git", []string{"clone", tc.input, filepath.Join(f.agent, "git", "github.com", "nonexistent", "repo")}, "")
			}
		})
	}
}

func BenchmarkPackageLocalInstallProgress(b *testing.B) {
	cwd, agent := b.TempDir(), b.TempDir()
	path := filepath.Join(cwd, "ext.ts")
	if err := os.WriteFile(path, []byte("export default function() {}"), 0o600); err != nil {
		b.Fatal(err)
	}
	settings := codingagent.NewSettingsManager(cwd, agent)
	pkg := codingagent.PackageSource{Source: path}
	callback := func(event packagemanager.ProgressEvent) {
		if event.Source != path || event.Action != "install" {
			b.Fatal("incorrect progress")
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		if err := packagemanager.InstallPackageArtifacts(cwd, settings.AgentDir(), settings, pkg, false, callback); err != nil {
			b.Fatal(err)
		}
	}
}

// packages/coding-agent/test/package-manager.test.ts:1266 passes an already parsed traversal source to each production Git install-path boundary.
func TestPackageGitInstallRootTraversalUpstream(t *testing.T) {
	f := newPackageResourceFixture(t)
	ref := source.Ref{Kind: source.KindGit, GitRepo: "git@evil.example:../../victim/repo", GitHost: "evil.example", GitPath: "../../victim/repo"}
	for _, scope := range []string{"user", "project", "temporary"} {
		t.Run(scope, func(t *testing.T) {
			var err error
			if scope == "temporary" {
				_, err = packagemanager.TemporaryGitCheckoutPath(f.agent, ref)
			} else {
				root := filepath.Join(f.agent, "git")
				if scope == "project" {
					root = filepath.Join(codingagent.ProjectConfigDir(f.cwd), "git")
				}
				_, err = packagemanager.GitCheckoutRelative(runtime.GOOS, root, ref)
			}
			if err == nil || !strings.Contains(err.Error(), "outside package install root") {
				t.Fatalf("error=%v, want outside package install root", err)
			}
		})
	}
}
