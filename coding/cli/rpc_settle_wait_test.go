package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/coding/pigversion"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// rpcSettlePeer is the TCP peer of the testdata/rpc-settle-wait extensions: a handler or command of theirs dials it, announces itself with a "waiting" line and returns when the peer writes a line back.
type rpcSettlePeer struct {
	t  *testing.T
	ln net.Listener
}

func newRPCSettlePeer(t *testing.T) *rpcSettlePeer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	return &rpcSettlePeer{t: t, ln: ln}
}

func (p *rpcSettlePeer) addr() string { return p.ln.Addr().String() }

// accept returns the connection of the next waiting handler once it announced itself, so the handler is known to be inside its wait.
func (p *rpcSettlePeer) accept() net.Conn {
	p.t.Helper()
	deadline := time.Now().Add(testbudget.Wait(p.t))
	if tcp, ok := p.ln.(*net.TCPListener); ok {
		_ = tcp.SetDeadline(deadline)
	}
	conn, err := p.ln.Accept()
	if err != nil {
		p.t.Fatalf("no handler dialed the peer: %v", err)
	}
	p.t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetReadDeadline(deadline)
	if line, err := bufio.NewReader(conn).ReadString('\n'); err != nil || line != "waiting\n" {
		p.t.Fatalf("handler announced %q, %v; want \"waiting\"", line, err)
	}
	return conn
}

// rpcSettleImplementation starts testdata/rpc-settle-wait in one SDK realization, or Pi itself, with the peer at addr.
type rpcSettleImplementation struct {
	name  string
	start func(t *testing.T, env ...string) *rpcProcess
}

func startRPCSettleWaitPig(t *testing.T, extension string, extraEnv []string) *rpcProcess {
	t.Helper()
	return startRPCSettleWaitPigWith(t, extraEnv, "-e", extension)
}

// startRPCSettleWaitPigPacked loads an empty sibling extension ahead of the fixture: both run in one Node process (D20).
func startRPCSettleWaitPigPacked(t *testing.T, extension string, extraEnv []string) *rpcProcess {
	t.Helper()
	sibling := filepath.Join(t.TempDir(), "sibling.mjs")
	if err := os.WriteFile(sibling, []byte("export default function () {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return startRPCSettleWaitPigWith(t, extraEnv, "-e", sibling, "-e", extension)
}

func startRPCSettleWaitPigWith(t *testing.T, extraEnv []string, extensions ...string) *rpcProcess {
	t.Helper()
	home := t.TempDir()
	env := []string{"HOME=" + home, "PIG_HOME=" + filepath.Join(home, ".pig"), "PIG_CODING_AGENT_DIR=" + filepath.Join(home, "agent"), "PIG_TEST_FAUX=1", "PIG_TEST_FAUX_SCENARIO=parity-basic"}
	env = append(env, extraEnv...)
	args := []string{"--no-extensions", "--no-skills", "--no-prompt-templates", "--no-session", "--model", "test-faux/faux-1"}
	return startRPCProcessAt(t, t.TempDir(), env, append(args, extensions...)...)
}

func startRPCSettleWaitPi(t *testing.T, extraEnv ...string) *rpcProcess {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	piRoot := filepath.Join(root, "extensions", "sdk-ts", "node_modules", "@earendil-works", "pi-coding-agent")
	metadata, err := os.ReadFile(filepath.Join(piRoot, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct{ Version string }
	if err := json.Unmarshal(metadata, &pkg); err != nil || pkg.Version != pigversion.PigVersion {
		t.Fatalf("Pi version = %q, %v", pkg.Version, err)
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	env := []string{"HOME=" + home, "PI_CODING_AGENT_DIR=" + filepath.Join(home, "agent")}
	env = append(env, extraEnv...)
	args := []string{filepath.Join(piRoot, "dist", "cli.js"), "--mode", "rpc", "--no-extensions", "--no-skills", "--no-prompt-templates", "--no-session", "--model", "test-faux/faux-1",
		"-e", filepath.Join(root, "test", "parity", "testdata", "test-faux-provider.ts"), "-e", filepath.Join(root, "coding", "cli", "testdata", "rpc-settle-wait.mjs")}
	return startJSONLProcessAt(t, t.TempDir(), env, node, args...)
}

func rpcSettleImplementations(t *testing.T) []rpcSettleImplementation {
	t.Helper()
	node, err := filepath.Abs(filepath.Join("testdata", "rpc-settle-wait.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	python, err := filepath.Abs(filepath.Join("testdata", "rpc-settle-wait.py"))
	if err != nil {
		t.Fatal(err)
	}
	lisp, err := filepath.Abs(filepath.Join("testdata", "rpc-settle-wait.lisp"))
	if err != nil {
		t.Fatal(err)
	}
	return []rpcSettleImplementation{
		{"pi", startRPCSettleWaitPi},
		{"pig-node", func(t *testing.T, env ...string) *rpcProcess { return startRPCSettleWaitPig(t, node, env) }},
		{"pig-node-packed", func(t *testing.T, env ...string) *rpcProcess { return startRPCSettleWaitPigPacked(t, node, env) }},
		{"pig-go", func(t *testing.T, env ...string) *rpcProcess {
			return startRPCSettleWaitPig(t, buildGoSDKFixture(t, "rpc-settle-wait-go"), env)
		}},
		{"pig-rust", func(t *testing.T, env ...string) *rpcProcess {
			return startRPCSettleWaitPig(t, buildRustSettleWait(t), env)
		}},
		{"pig-python", func(t *testing.T, env ...string) *rpcProcess { return startRPCSettleWaitPig(t, python, env) }},
		{"pig-lisp", func(t *testing.T, env ...string) *rpcProcess { return startRPCSettleWaitPig(t, lisp, env) }},
	}
}

// buildRustSettleWait builds testdata/rpc-settle-wait-rs once per test process and returns the executable.
func buildRustSettleWait(t *testing.T) string {
	t.Helper()
	return buildRustSDKFixture(t, "rpc-settle-wait-rs")
}

// rpcSettleNodeImplementations are Pi and Pig's Node runtime, alone in its process and packed with a sibling extension (D20). The runtime reports the end of a Node handler's event-loop window (D86), so these rows answer alike.
func rpcSettleNodeImplementations(t *testing.T) []rpcSettleImplementation {
	t.Helper()
	var impls []rpcSettleImplementation
	for _, impl := range rpcSettleImplementations(t) {
		if impl.name == "pi" || strings.HasPrefix(impl.name, "pig-node") {
			impls = append(impls, impl)
		}
	}
	return impls
}

// rpcLabel names a record for an order assertion: a response by its id, anything else by its type.
func rpcLabel(r rpcRecord) string {
	if id, ok := r["id"].(string); ok && r["type"] == "response" {
		return "response " + id
	}
	return fmt.Sprint(r["type"])
}

// startWaitingNodeInput starts impl with an input handler that waits on the peer, sends the prompt p and returns once the handler is inside its wait.
func startWaitingNodeInput(t *testing.T, impl rpcSettleImplementation, env ...string) (*rpcProcess, net.Conn) {
	t.Helper()
	peer := newRPCSettlePeer(t)
	p := impl.start(t, append([]string{"RPC_SETTLE_INPUT_ADDR=" + peer.addr()}, env...)...)
	awaitReady(p)
	p.sendJSON(map[string]any{"id": "p", "type": "prompt", "message": "hello"})
	return p, peer.accept()
}

// rpcWaitLabels consumes records until done reports true and returns the labels of the ones that order a conversation with a waiting handler: responses, extension errors and the run's start, end and settle.
func rpcWaitLabels(p *rpcProcess, what string, done func(rpcRecord) bool) []string {
	var labels []string
	p.await(what, func(r rpcRecord) bool {
		switch r["type"] {
		case "response", "extension_error", "agent_start", "agent_end", "agent_settled":
			labels = append(labels, rpcLabel(r))
		}
		return done(r)
	})
	return labels
}

func rpcResponseTo(id string) func(rpcRecord) bool {
	return func(r rpcRecord) bool { return r["type"] == "response" && r["id"] == id }
}

// A Go handler that computes for longer than HandlerWaitQuantum without waiting is taken to wait (D86), so a get_state sent meanwhile is answered during it and the command's own response follows when it returns. Pi's loop, which the computation would block, answers it afterwards; the runtime cannot tell the two, which D86 records. The command busy-loops on a flag that the peer's line sets, so the test, not a clock, ends the computation; the control is TestRPCCommandAfterAgentEndAnswersAfterFastSettleHandlerAcrossSDKs, where a handler that answers within the quantum holds stdin.
func TestRPCCommandDuringGoHandlerComputationAnswersDuringIt(t *testing.T) {
	peer := newRPCSettlePeer(t)
	p := startRPCSettleWaitPig(t, buildGoSDKFixture(t, "rpc-settle-wait-go"), []string{"RPC_SETTLE_ADDR=" + peer.addr()})
	awaitReady(p)
	p.sendJSON(map[string]any{"id": "h", "type": "prompt", "message": "/spin"})
	conn := peer.accept()
	p.sendJSON(map[string]any{"id": "s", "type": "get_state"})
	var seen []string
	p.await("the get_state response while the command computes", func(r rpcRecord) bool {
		seen = append(seen, fmt.Sprint(r["type"]))
		return r["id"] == "s"
	})
	if want := []string{"response"}; !slices.Equal(seen, want) {
		t.Fatalf("records before the command returned = %v, want %v\n%s", seen, want, p.stderr.String())
	}
	if _, err := conn.Write([]byte("go\n")); err != nil {
		t.Fatal(err)
	}
	p.await("the command's response", func(r rpcRecord) bool { return r["id"] == "h" })
	p.closeAndWait("after the command returned")
}
