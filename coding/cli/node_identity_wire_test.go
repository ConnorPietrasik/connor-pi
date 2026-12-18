package cli

import (
	"net/http"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// piIdentity matches values Pi sends to identify itself: pi.dev, a bare "pi"
// or "Pi", pi-coding-agent, and pi/<version> or "pi (<platform>...)" user agents.
var piIdentity = regexp.MustCompile(`(?i)(^pi$|^pi[ /(]|pi\.dev|^pi-coding-agent$)`)

type identityRecorder struct {
	mu       sync.Mutex
	requests []http.Header
}

func (r *identityRecorder) snapshot() []http.Header {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]http.Header(nil), r.requests...)
}

// realNodeDir names the directory of the node executable itself: the test
// runs with a temporary HOME, under which a version-manager shim cannot resolve.
func realNodeDir(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("node", "-p", "process.execPath").Output()
	if err != nil {
		t.Fatalf("node is required for the Node extension runtime: %v", err)
	}
	return filepath.Dir(strings.TrimSpace(string(out)))
}
