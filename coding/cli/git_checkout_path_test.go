package cli

import (
	"path/filepath"
	"testing"

	sourceref "github.com/Pi-in-Go/PiG/coding/source"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/packagemanager"
)

// A Git source checks out to <install root>/<host>/<repository path>; a
// git:file:// source checks out to <host>/<12 hex of the path's sha256>/<basename>
// so the path stays short.
func TestGitCheckoutPathOnThisPlatform(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("PIG_CODING_AGENT_DIR", agentDir)
	root := codingagent.GitInstallRoot("", agentDir, false)

	got, err := packagemanager.GitCheckoutPath(t.TempDir(), agentDir, "git:file://localhost/C:/Users/me/owner/piglet.git", false)
	if want := filepath.Join(root, "localhost", "a91ac64502db", "piglet"); err != nil || got != want {
		t.Fatalf("file URL checkout = %q, %v; want %q", got, err, want)
	}

	for _, source := range []string{"git:https://example.com/owner/repo:stream", "git:https://example.com/C:/owner/repo"} {
		if _, err := packagemanager.GitCheckoutPath(t.TempDir(), agentDir, source, false); err != nil {
			t.Errorf("%s: %v; a ':' segment is an ordinary name here", source, err)
		}
	}
}

// GitCheckoutRelative lays out the host then the repository path, and a file:// source
// by digest and basename.
func TestGitCheckoutRelative(t *testing.T) {
	for _, tc := range []struct {
		source string
		want   []string
	}{
		{"git:file://localhost/C:/Users/me/owner/piglet.git", []string{"localhost", "a91ac64502db", "piglet"}},
		{"git:file://localhost/d:/src/owner/piglet", []string{"localhost", "31ec0c491be0", "piglet"}},
		{"git:https://example.com/owner/repo", []string{"example.com", "owner", "repo"}},
		{"git:https://example.com/owner/repo:stream", []string{"example.com", "owner", "repo:stream"}},
		{"git:https://example.com/C:/owner/repo", []string{"example.com", "C:", "owner", "repo"}},
		{"git:file://localhost/tmp/x/piglet", []string{"localhost", "fdb4f8773215", "piglet"}},
	} {
		ref, err := sourceref.Parse(tc.source, sourceref.Options{Bare: sourceref.BareReject})
		if err != nil {
			t.Fatalf("parse %s: %v", tc.source, err)
		}
		got, err := packagemanager.GitCheckoutRelative("root", ref)
		if want := filepath.Join(tc.want...); err != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", tc.source, got, err, want)
		}
	}
}
