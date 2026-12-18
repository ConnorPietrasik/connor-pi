package cli

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// rpcLines is the client of one RPC stream that keeps every line the server wrote, verbatim.
type rpcLines struct {
	t      *testing.T
	in     io.WriteCloser
	lines  chan string
	seen   []string
	stderr *lockedBuffer
	budget time.Duration
	// gate is held while the client does not read its stream.
	gate sync.Mutex
}

func newRPCLines(t *testing.T, in io.WriteCloser, out io.Reader, stderr *lockedBuffer) *rpcLines {
	t.Helper()
	c := &rpcLines{t: t, in: in, lines: make(chan string, 1<<16), stderr: stderr, budget: testbudget.Wait(t)}
	go func() {
		defer close(c.lines)
		r := bufio.NewReaderSize(out, 1<<16)
		for {
			c.passGate()
			line, err := r.ReadString('\n')
			if line != "" {
				c.lines <- strings.TrimSuffix(line, "\n")
			}
			if err != nil {
				return
			}
		}
	}()
	return c
}

// startRPCLines starts `pig --mode rpc` over dir with the plugin UI fixture loaded.
func startRPCLines(t *testing.T, dir string, env []string, args ...string) *rpcLines {
	t.Helper()
	fixture, err := filepath.Abs(filepath.Join("testdata", "rpc-ui-view.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	argv := append([]string{"--mode", "rpc", "--model", "test-faux/echo", "--no-session", "-e", fixture}, args...)
	cmd := exec.Command(buildPigBinaryForSignalTest(t), argv...)
	cmd.Env = append(append(os.Environ(), listenEnv(t, dir)...), env...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr := &lockedBuffer{}
	cmd.Stderr = stderr
	cmd.WaitDelay = 10 * time.Second
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	return newRPCLines(t, stdin, stdout, stderr)
}

func (c *rpcLines) send(line string) {
	c.t.Helper()
	if _, err := io.WriteString(c.in, line+"\n"); err != nil {
		c.t.Fatal(err)
	}
}

// until consumes lines until done reports true and returns that line and its record.
func (c *rpcLines) until(what string, done func(record map[string]any) bool) (string, map[string]any) {
	c.t.Helper()
	timer := time.NewTimer(c.budget)
	defer timer.Stop()
	for {
		select {
		case line, ok := <-c.lines:
			if !ok {
				c.t.Fatalf("the output ended before %s\n%s", what, c.stderr.String())
			}
			c.seen = append(c.seen, line)
			var record map[string]any
			if err := json.Unmarshal([]byte(line), &record); err != nil {
				c.t.Fatalf("line %q is not a JSON object: %v", line, err)
			}
			if done(record) {
				return line, record
			}
		case <-timer.C:
			c.t.Fatalf("%s timed out after %s; lines so far:\n%s\n%s", what, c.budget, strings.Join(c.seen, "\n"), c.stderr.String())
		}
	}
}

// response consumes lines until the response of command to the request id.
func (c *rpcLines) response(id, command string) (string, map[string]any) {
	c.t.Helper()
	return c.until("the "+command+" response to "+id, func(record map[string]any) bool {
		return record["type"] == "response" && record["id"] == id && record["command"] == command
	})
}

// request sends a command line and returns its response.
func (c *rpcLines) request(line string) (string, map[string]any) {
	c.t.Helper()
	var head struct{ ID, Type string }
	if err := json.Unmarshal([]byte(line), &head); err != nil || head.ID == "" {
		c.t.Fatalf("request %q needs a string id and a type: %v", line, err)
	}
	c.send(line)
	return c.response(head.ID, head.Type)
}

// end closes the input and returns every line the server wrote.
func (c *rpcLines) end() []string {
	c.t.Helper()
	_ = c.in.Close()
	timer := time.NewTimer(c.budget)
	defer timer.Stop()
	for {
		select {
		case line, ok := <-c.lines:
			if !ok {
				return c.seen
			}
			c.seen = append(c.seen, line)
		case <-timer.C:
			c.t.Fatalf("the output did not end after the input closed\n%s", c.stderr.String())
		}
	}
}

var rpcViewRunIDs = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

const rpcViewAbilities = `{"slots":["panel"],"nodes":["text"],"markdown":false,"imageFormats":[],"limits":{"nodes":64,"depth":8,"snapshotBytes":65536,"textBytes":4096,"mounts":8,"intentArgBytes":100},"input":{"keyboard":true,"pointer":true,"text":true}}`

// passGate returns once the gate is free: the reader goroutine stops here while the test holds the gate.
func (c *rpcLines) passGate() {
	c.gate.Lock()
	defer c.gate.Unlock()
}
