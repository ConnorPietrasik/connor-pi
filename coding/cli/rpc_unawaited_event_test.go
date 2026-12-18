package cli

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// unawaitedPeer is the TCP peer of the session_info_changed and thinking_level_select handlers of testdata/rpc-settle-wait (RPC_NAME_ADDR): a
// handler dials it, announces itself with a "waiting" line and returns when the peer writes a line back. With auto >= 0 the peer writes that long
// after the announcement; otherwise it writes when the test calls release.
type unawaitedPeer struct {
	ln      net.Listener
	auto    time.Duration
	waiting chan struct{}
	mu      sync.Mutex
	held    []net.Conn
}

func (p *unawaitedPeer) addr() string { return p.ln.Addr().String() }

// awaitHandler returns once a handler announced itself, so it is known to be inside its wait.
func (p *unawaitedPeer) awaitHandler(t *testing.T) {
	t.Helper()
	select {
	case <-p.waiting:
	case <-time.After(testbudget.Wait(t)):
		t.Fatal("no handler dialed the peer")
	}
}

// release lets every handler that waits on the peer return.
func (p *unawaitedPeer) release() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, conn := range p.held {
		_, _ = conn.Write([]byte("go\n"))
	}
}

// unawaitedImplementation starts testdata/rpc-settle-wait in one SDK realization, or Pi itself, with a reasoning model so that set_thinking_level changes the level.
type unawaitedImplementation struct {
	name string
	// node is true for Pi and for the Node runtime, which report the end of a handler's synchronous part exactly.
	node  bool
	start func(t *testing.T, env ...string) *rpcProcess
}

// writeReasoningModel writes the models.json of a reasoning model nothing is ever sent to, into agentDir.
func writeReasoningModel(t *testing.T, agentDir string) {
	t.Helper()
	if err := os.MkdirAll(agentDir, 0o700); err != nil {
		t.Fatal(err)
	}
	models := `{"providers":{"probe":{"baseUrl":"http://127.0.0.1:1","apiKey":"unused","api":"openai-completions","models":[{"id":"r1","name":"R1","reasoning":true}]}}}`
	if err := os.WriteFile(filepath.Join(agentDir, "models.json"), []byte(models), 0o600); err != nil {
		t.Fatal(err)
	}
}

func startUnawaitedPig(t *testing.T, extension string, extraEnv []string) *rpcProcess {
	t.Helper()
	home := t.TempDir()
	agent := filepath.Join(home, "agent")
	writeReasoningModel(t, agent)
	env := []string{"HOME=" + home, "PIG_HOME=" + filepath.Join(home, ".pig"), "PIG_CODING_AGENT_DIR=" + agent}
	env = append(env, extraEnv...)
	return startRPCProcessAt(t, t.TempDir(), env, "--no-extensions", "--no-skills", "--no-prompt-templates", "--no-session", "--model", "probe/r1", "-e", extension)
}

func startUnawaitedPi(t *testing.T, extraEnv ...string) *rpcProcess {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	piRoot := filepath.Join(root, "extensions", "sdk-ts", "node_modules", "@earendil-works", "pi-coding-agent")
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	agent := filepath.Join(home, "agent")
	writeReasoningModel(t, agent)
	env := []string{"HOME=" + home, "PI_CODING_AGENT_DIR=" + agent}
	env = append(env, extraEnv...)
	args := []string{filepath.Join(piRoot, "dist", "cli.js"), "--mode", "rpc", "--no-extensions", "--no-skills", "--no-prompt-templates", "--no-session", "--model", "probe/r1",
		"-e", filepath.Join(root, "coding", "cli", "testdata", "rpc-settle-wait.mjs")}
	return startJSONLProcessAt(t, t.TempDir(), env, node, args...)
}

// unawaitedImplementations builds each fixture once for the test t.
func unawaitedImplementations(t *testing.T) []unawaitedImplementation {
	t.Helper()
	abs := func(name string) string {
		path, err := filepath.Abs(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	node := abs("rpc-settle-wait.mjs")
	goFixture := buildGoSDKFixture(t, "rpc-settle-wait-go")
	return []unawaitedImplementation{
		{"pi", true, startUnawaitedPi},
		{"pig-node", true, func(t *testing.T, env ...string) *rpcProcess { return startUnawaitedPig(t, node, env) }},
		{"pig-go", false, func(t *testing.T, env ...string) *rpcProcess { return startUnawaitedPig(t, goFixture, env) }},
	}
}

// unawaitedCall is one RPC command whose Session call Pi follows with `void this._extensionRunner.emit(...)`.
type unawaitedCall struct {
	command string
	event   string
	// message is the command's n'th request; every request changes what it sets, so that it emits its event.
	message func(id string, n int) map[string]any
}

func isNameHandlerDone(r rpcRecord, event string) bool {
	return r["type"] == "extension_ui_request" && r["method"] == "notify" && r["message"] == "name-handler-done:"+event
}

// unawaitedOutcome is what a client sees of one request: how long the reply took and whether the handler's effect, its notification, came first.
type unawaitedOutcome struct {
	replied       bool
	reply         time.Duration
	effectFirst   bool
	effectArrived bool
}

// callAndObserve sends request and reads records until its reply, or until limit has passed without one. With drain it then waits for the handler's notification.
func callAndObserve(p *rpcProcess, event string, request map[string]any, limit time.Duration, drain bool) unawaitedOutcome {
	p.t.Helper()
	var out unawaitedOutcome
	start := time.Now()
	p.sendJSON(request)
	timer := time.NewTimer(limit)
	defer timer.Stop()
	for !out.replied || (drain && !out.effectArrived) {
		select {
		case r, ok := <-p.records:
			if !ok {
				p.t.Fatalf("RPC output ended: %v\n%s", p.outputError(), p.stderr.String())
			}
			switch {
			case r["type"] == "response" && r["id"] == request["id"]:
				out.replied, out.reply = true, time.Since(start)
				if r["success"] != true {
					p.t.Fatalf("%v failed: %v", request["type"], r)
				}
			case isNameHandlerDone(r, event):
				out.effectArrived = true
				out.effectFirst = !out.replied
			}
		case <-timer.C:
			return out
		}
		if out.replied && !drain {
			return out
		}
	}
	return out
}
