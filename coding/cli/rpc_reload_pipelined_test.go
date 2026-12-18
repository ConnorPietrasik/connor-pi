package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// Pi's RPC mode dispatches every stdin line as it is read and awaits none of them (rpc-mode.ts:832-834 `void handleInputLine(line)`, :415 `void session.prompt(...)`). What orders a record written behind a command that calls ctx.reload() is Pi's one event loop: session.reload() (agent-session.ts:3815-3861) awaits session_shutdown, the loaders, session_start and resources_discover in one chain, and the command that awaited it answers in the microtasks of its end, so no stdin chunk is read inside the chain unless a handler of it waits on a timer or I/O.
//
// Probed against Pi 1.5.2 with these fixtures' shapes (ping marks the generation that ran it):
//   - /rl and /ping in one chunk: the ping runs on the old generation before the reload goes past its first await; responses ping, rl.
//   - /ping written while the reload runs: it runs on the reloaded generation after the reload; responses rl, ping.
//   - /ping written while a session_start handler of the reload awaits a timer: it runs on the reloaded generation during the wait; responses ping, rl.
//   - a command in flight when the reload starts goes on with a stale ctx: its ctx.ui throws Pi's stale message, which RPC reports as extension_error, and its prompt still answers.
//
// The fixtures (testdata/rpc-reload.mjs, testdata/rpc-reload-go) gate each interleaving on files in RL_DIR, so no test depends on how long a reload takes. The expected streams are Pi 1.5.2's for the same fixture and steps.

// reloadRPC is one RPC process serving a reload fixture, with the directory its gates live in.
type reloadRPC struct {
	p   *rpcProcess
	dir string
}

// reloadFixture returns the Node or Go reload fixture as RPC mode's -e takes it.
func reloadFixture(t *testing.T, sdk string) string {
	t.Helper()
	var fixture string
	switch sdk {
	case "node":
		var err error
		if fixture, err = filepath.Abs("testdata/rpc-reload.mjs"); err != nil {
			t.Fatal(err)
		}
	case "go":
		source, err := os.ReadFile("testdata/rpc-reload-go/extension.go")
		if err != nil {
			t.Fatal(err)
		}
		fixture = filepath.Join(t.TempDir(), "rlfix")
		if err := os.MkdirAll(fixture, 0o755); err != nil {
			t.Fatal(err)
		}
		mod := fmt.Sprintf("module example.com/rlfix\n\ngo 1.26\n\nrequire github.com/Pi-in-Go/PiG/extensions/sdk v0.3.0\n\nreplace github.com/Pi-in-Go/PiG/extensions/sdk => %s\n", filepath.Join(fixtureSourceRoot, "extensions", "sdk"))
		for name, content := range map[string][]byte{"go.mod": []byte(mod), "extension.go": source} {
			if err := os.WriteFile(filepath.Join(fixture, name), content, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	return fixture
}

// startReloadRPC starts RPC mode with the Node or Go reload fixture; env adds the fixture's switches.
func startReloadRPC(t *testing.T, sdk string, env ...string) *reloadRPC {
	t.Helper()
	return startReloadRPCWith(t, env, reloadFixture(t, sdk))
}

// startReloadRPCWith starts RPC mode with the given extensions, in their order; RL_DIR names the directory their gates live in.
func startReloadRPCWith(t *testing.T, env []string, extensions ...string) *reloadRPC {
	t.Helper()
	home, dir := t.TempDir(), t.TempDir()
	args := []string{"--no-session", "--model", "test-faux/faux-1"}
	for _, extension := range extensions {
		args = append(args, "-e", extension)
	}
	p := startRPCProcessAt(t, t.TempDir(), append([]string{
		"HOME=" + home, "USERPROFILE=" + home, "PIG_HOME=" + home, "PIG_CODING_AGENT_DIR=" + filepath.Join(home, "agent"), "PI_CODING_AGENT_DIR=",
		"PIG_TEST_FAUX=1", "PIG_OFFLINE=1", "RL_DIR=" + dir,
	}, env...), args...)
	return &reloadRPC{p: p, dir: dir}
}

func (f *reloadRPC) prompt(id, message string) string {
	return fmt.Sprintf(`{"id":%q,"type":"prompt","message":%q}`, id, message)
}

// open creates a gate file the fixture waits for.
func (f *reloadRPC) open(gate string) {
	f.p.t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, gate), nil, 0o600); err != nil {
		f.p.t.Fatal(err)
	}
}

// reached waits for a marker file the fixture writes when it reaches a point no record reports.
func (f *reloadRPC) reached(marker string) {
	f.p.t.Helper()
	deadline := time.Now().Add(testbudget.Wait(f.p.t))
	for {
		if _, err := os.Stat(filepath.Join(f.dir, marker)); err == nil {
			return
		}
		if time.Now().After(deadline) {
			f.p.t.Fatalf("the fixture never wrote %s\n%s", marker, f.p.stderr.String())
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// reloadToken names what a client can order in the stream: a notification, a dialog, an extension error or a response. Other records give "".
func reloadToken(record rpcRecord) string {
	switch record["type"] {
	case "response":
		return fmt.Sprintf("response %v success=%v", record["id"], record["success"])
	case "extension_error":
		message, _ := record["error"].(string)
		if strings.HasPrefix(message, "This extension ctx is stale after session replacement or reload.") {
			message = "stale ctx"
		}
		return fmt.Sprintf("extension_error %v: %s", record["extensionPath"], message)
	case "extension_ui_request":
		if record["method"] == "notify" {
			return fmt.Sprintf("notify %v", record["message"])
		}
		return fmt.Sprintf("%v %v", record["method"], record["title"])
	}
	return ""
}

// through returns the tokens of the records up to and including the one whose token is last.
func (f *reloadRPC) through(last string) []string {
	f.p.t.Helper()
	var tokens []string
	f.p.awaitProgress(func() string { return fmt.Sprintf("%q after %q", last, tokens) }, func(record rpcRecord) bool {
		token := reloadToken(record)
		if token == "" {
			return false
		}
		tokens = append(tokens, token)
		return token == last
	})
	return tokens
}

// finish proves the command loop goes on: a state query answers, and stdin's end ends the process.
func (f *reloadRPC) finish() {
	f.p.t.Helper()
	f.p.send(`{"id":"state","type":"get_state"}`)
	if got, want := f.through("response state success=true"), []string{"response state success=true"}; !slices.Equal(got, want) {
		f.p.t.Fatalf("after the reload the stream carried %q, want %q", got, want)
	}
	f.p.closeAndWait("the reload settled")
}

// expectStream sends nothing: it requires the tokens up to last to be want.
func (f *reloadRPC) expectStream(what string, want ...string) {
	f.p.t.Helper()
	if got := f.through(want[len(want)-1]); !slices.Equal(got, want) {
		f.p.t.Fatalf("%s: %q, want %q", what, got, want)
	}
}

// awaitDialog returns the id of the input dialog a handler opened.
func (f *reloadRPC) awaitDialog(title string) string {
	f.p.t.Helper()
	var id string
	f.p.await("the "+title+" dialog", func(record rpcRecord) bool {
		if record["type"] == "extension_ui_request" && record["method"] == "input" && record["title"] == title {
			id, _ = record["id"].(string)
		}
		return id != ""
	})
	return id
}

func (f *reloadRPC) answer(dialog string) string {
	return fmt.Sprintf(`{"type":"extension_ui_response","id":%q,"value":"v"}`, dialog)
}
