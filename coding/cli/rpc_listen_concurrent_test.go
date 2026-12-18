//go:build linux

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func requireNoServerRace(t *testing.T, server *listenServer) {
	t.Helper()
	if strings.Contains(server.stderr(), "DATA RACE") {
		t.Fatalf("the server reported a data race:\n%s", server.stderr())
	}
}

// goLinks counts the Go links a default --listen server runs while sessions start: the startup build sees no extension, then the Go counter fixture appears and `sessions` connections start at the same time, each building it. One link is one compiled cell binary; two sessions that need the same extension must not compile it twice (D232: the content-addressed publisher takes a per-digest lock).
func goLinks(t *testing.T, sessions int) int {
	t.Helper()
	dir := listenTempDir(t)
	log := filepath.Join(dir, "links.log")
	script := filepath.Join(dir, "toolexec.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ncase \"$1\" in */link) echo link >> \"$LINK_LOG\" ;; esac\nexec \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "pig.sock")
	env := append(listenEnv(t, dir), "GOFLAGS=-toolexec="+script, "LINK_LOG="+log, "PIG_TEST_FAUX_SCENARIO=parity-basic")
	server := startListenServerBinary(t, listenTestBinary(t), env, "--mode", "rpc", "--listen", path, "--model", "test-faux/faux-1", "--no-session")
	server.path = path
	requestResponse(server.dial(), "ready", "get_state")
	installListenGoExtension(t, filepath.Join(dir, "agent", "extensions"))
	conns := make([]*rpcProcess, sessions)
	for i := range conns {
		conns[i] = server.dial()
		conns[i].sendJSON(map[string]any{"id": "ready", "type": "get_state"})
	}
	for _, p := range conns {
		p.await("get_state response", func(r rpcRecord) bool { return r["type"] == "response" && r["id"] == "ready" })
	}
	for i, p := range conns {
		if got := callTool(p, "go_counter"); got != "1" {
			t.Fatalf("session %d go_counter = %q, want 1: the extension did not load\n%s", i+1, got, server.stderr())
		}
	}
	requireNoServerRace(t, server)
	data, _ := os.ReadFile(log)
	return strings.Count(string(data), "link")
}

func TestListenConcurrentSessionsBuildAnExtensionOnce(t *testing.T) {
	one := goLinks(t, 1)
	if one == 0 {
		t.Fatal("the toolexec wrapper saw no link: the build did not run through it")
	}
	if two := goLinks(t, 2); two != one {
		t.Fatalf("two concurrent sessions ran %d Go links, one session ran %d: the extension was built more than once", two, one)
	}
}
