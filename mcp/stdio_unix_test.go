//go:build linux

package mcp_test

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/mcp"
)

// Ports packages/mcp/test/stdio.test.ts (skipIf win32: process groups and signals).

func TestStdioTransportKillsAServerThatIgnoresShutdownIncludingItsChildren(t *testing.T) {
	command, args, env := fixtureStdioOptions("stubborn-server")
	transport := mcp.NewStdioTransport(mcp.StdioTransportOptions{Command: command, Args: args, Env: env, CloseTimeoutMs: 100})
	client := mcp.NewClient(mcp.ClientOptions{Name: "stdio-test", Version: "1.0.0"})
	if _, err := client.Connect(t.Context(), transport); err != nil {
		t.Fatal(err)
	}
	killGroupOnCleanup(t, transport.PID())
	pattern := regexp.MustCompile(`grandchild (\d+)`)
	grandchild := 0
	for i := 0; i < 100 && grandchild == 0; i++ {
		if match := pattern.FindStringSubmatch(transport.Stderr()); match != nil {
			grandchild, _ = strconv.Atoi(match[1])
		} else {
			time.Sleep(10 * time.Millisecond)
		}
	}
	if grandchild == 0 {
		t.Fatal("no grandchild pid in stderr")
	}

	startedAt := time.Now()
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(startedAt); elapsed >= 5*time.Second {
		t.Fatalf("close took %s", elapsed)
	}
	alive := true
	for i := 0; i < 100 && alive; i++ {
		if !processAlive(grandchild) {
			alive = false
		} else {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if alive {
		t.Fatalf("grandchild %d is still running", grandchild)
	}
}

func connectFixture(t *testing.T, name string, closeTimeoutMs int) (*mcp.Client, *mcp.StdioTransport) {
	t.Helper()
	command, args, env := fixtureStdioOptions(name)
	transport := mcp.NewStdioTransport(mcp.StdioTransportOptions{Command: command, Args: args, Env: env, CloseTimeoutMs: closeTimeoutMs})
	client := mcp.NewClient(mcp.ClientOptions{Name: "stdio-test", Version: "1.0.0"})
	if _, err := client.Connect(t.Context(), transport); err != nil {
		t.Fatal(err)
	}
	killGroupOnCleanup(t, transport.PID())
	return client, transport
}

// killGroupOnCleanup kills the server's process group when the test ends. The fixtures ignore stdin EOF or SIGTERM, or leave a child that sleeps forever, so a test that fails before the transport's close stages run would otherwise leave them running after go test exits. The assertions still rest on the transport alone: the cleanup runs after them.
func killGroupOnCleanup(t *testing.T, pid int) {
	t.Helper()
	if pid <= 0 {
		t.Fatalf("server pid = %d", pid)
	}
	t.Cleanup(func() { _ = syscall.Kill(-pid, syscall.SIGKILL) })
}

// processAlive reports whether pid is a process that still runs. A zombie does not: it was signalled and waits only for a
// parent to reap it, and a container whose PID 1 reaps nothing leaves one behind forever.
func processAlive(pid int) bool {
	if syscall.Kill(pid, 0) != nil {
		return false
	}
	state, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return true
	}
	// The state follows the command, which holds spaces and parentheses: the last field before it.
	fields := strings.Fields(string(state))
	return len(fields) < 3 || fields[2] != "Z"
}

func waitProcessGone(t *testing.T, pid int) {
	t.Helper()
	for range 100 {
		if !processAlive(pid) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("process %d is still running", pid)
}

// Regression: SIGTERM follows the grace period, so a server that ignores
// stdin EOF but obeys SIGTERM exits long before the SIGKILL stage.
func TestStdioTransportSendsSIGTERMAfterTheStdinGracePeriod(t *testing.T) {
	client, transport := connectFixture(t, "term-server", 10_000)
	pid := transport.PID()
	startedAt := time.Now()
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(startedAt); elapsed >= 5*time.Second {
		t.Fatalf("close took %s; SIGTERM did not follow the 500ms grace period", elapsed)
	}
	waitProcessGone(t, pid)
}
