//go:build linux

package cli

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"
)

const trustProbeExtension = `export default function (pi) {
  pi.registerCommand("trust-probe", { description: "present only when the project's extensions load", handler: async () => {} });
}
`

// listenCommandNames is the names get_commands lists in a session.
func listenCommandNames(p *rpcProcess, id string) []string {
	p.t.Helper()
	response := requestResponse(p, id, "get_commands")
	data, _ := response["data"].(map[string]any)
	list, _ := data["commands"].([]any)
	var names []string
	for _, item := range list {
		if command, ok := item.(map[string]any); ok {
			if name, ok := command["name"].(string); ok {
				names = append(names, name)
			}
		}
	}
	return names
}

// --listen never opens a network socket: its value is a path. A value that looks like host:port names a Unix socket file of that name in the working directory, and no
// TCP listener appears on the port. A URL names a path inside a directory that does not exist, so the server refuses to start (D232).
func TestListenNeverOpensATCPSocket(t *testing.T) {
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	if err := probe.Close(); err != nil {
		t.Fatal(err)
	}
	address := "127.0.0.1:" + strconv.Itoa(port)
	requireRefused := func(t *testing.T, server *listenServer) {
		t.Helper()
		conn, err := net.DialTimeout("tcp", address, time.Second)
		if err == nil {
			_ = conn.Close()
			t.Fatalf("a TCP connection to %s was accepted: --listen opened a network socket\n%s", address, server.stderr())
		}
		if !errors.Is(err, syscall.ECONNREFUSED) {
			t.Fatalf("dialing %s: %v, want connection refused", address, err)
		}
	}
	t.Run("host:port", func(t *testing.T) {
		dir := listenTempDir(t)
		server := startListenServerBinaryAt(t, dir, listenTestBinary(t), listenEnv(t, dir), "--mode", "rpc", "--listen", address, "--model", "test-faux/faux-1", "--no-session")
		server.path = filepath.Join(dir, address)
		requestResponse(server.dial(), "ready", "get_state")
		info, err := os.Lstat(server.path)
		if err != nil || info.Mode()&os.ModeSocket == 0 {
			t.Fatalf("the value %q did not become a Unix socket file in the working directory: %v, %v", address, info, err)
		}
		requireRefused(t, server)
	})
	t.Run("URL", func(t *testing.T) {
		dir := listenTempDir(t)
		server := startListenServerBinaryAt(t, dir, listenTestBinary(t), listenEnv(t, dir), "--mode", "rpc", "--listen", "tcp://"+address, "--model", "test-faux/faux-1", "--no-session")
		select {
		case <-server.exited:
		case <-time.After(server.budget):
			t.Fatalf("a --listen URL did not end the server\n%s", server.stderr())
		}
		if server.code != 1 {
			t.Fatalf("the server exited %d for a URL, want 1\n%s", server.code, server.stderr())
		}
		requireRefused(t, server)
	})
}
