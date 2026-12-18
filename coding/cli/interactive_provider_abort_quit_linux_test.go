//go:build linux

package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
	"github.com/Pi-in-Go/PiG/internal/testenv"
)

// quitProbeNode registers an extension provider whose stream shows "alpha beta " and then waits for the abort of its request. When the signal aborts it writes the file
// @SEEN@, and then: author-error pushes an error event that holds its partial and ends; author-ignores goes on for 0.3 s on a timer and completes; author-never does nothing
// more: it neither pushes nor ends its stream, and it holds no timer and no I/O; author-held does not go on with its stream either, but holds a timer.
const quitProbeNode = `import { writeFileSync } from "node:fs";
import { createAssistantMessageEventStream } from "@earendil-works/pi-ai";
const ids = ["author-error", "author-ignores", "author-never", "author-held"];
const usage = () => ({ input: 0, output: 0, cacheRead: 0, cacheWrite: 0, totalTokens: 0, cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, total: 0 } });
const aborted = (signal) => new Promise((resolve) => { if (signal.aborted) resolve(); else signal.addEventListener("abort", () => resolve(), { once: true }); });
const later = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
function streamProbe(model, context, options) {
  const output = { role: "assistant", content: [], api: model.api, provider: model.provider, model: model.id, usage: usage(), stopReason: "stop", timestamp: Date.now() };
  const block = { type: "text", text: "" };
  const stream = createAssistantMessageEventStream();
  const delta = (piece) => { block.text += piece; stream.push({ type: "text_delta", contentIndex: 0, delta: piece, partial: output }); };
  (async () => {
    stream.push({ type: "start", partial: output });
    output.content.push(block);
    stream.push({ type: "text_start", contentIndex: 0, partial: output });
    delta("alpha ");
    await later(5);
    delta("beta ");
    await aborted(options.signal);
    writeFileSync("@SEEN@", "abort");
    if (model.id === "author-error") {
      output.stopReason = "aborted";
      output.errorMessage = "the author saw the abort";
      stream.push({ type: "error", reason: "aborted", error: output });
      stream.end();
    } else if (model.id === "author-ignores") {
      await later(300);
      delta("gamma ");
      stream.push({ type: "text_end", contentIndex: 0, content: block.text, partial: output });
      stream.push({ type: "done", reason: "stop", message: output });
      stream.end();
    } else if (model.id === "author-held") {
      setInterval(() => {}, 1 << 30);
    }
  })();
  return stream;
}
export default function (pi) {
  pi.registerProvider("abort-probe", {
    baseUrl: "http://localhost:0", apiKey: "unused", api: "abort-probe-api",
    models: ids.map((id) => ({ id, name: id, api: "abort-probe-api", provider: "abort-probe", baseUrl: "http://localhost:0", reasoning: false, input: ["text"], cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 }, contextWindow: 128000, maxTokens: 4096 })),
    streamSimple: streamProbe,
  });
}
`

// quitProbeShutdownNever is a Node extension whose session_shutdown handler never settles and holds no timer and no I/O.
const quitProbeShutdownNever = `export default function (pi) {
  pi.on("session_shutdown", () => new Promise(() => {}));
}
`

// quitProbeGoModule is the go.mod of the Go probe; the argument is the directory of this tree's Go extension SDK.
const quitProbeGoModule = `module provider-abort-go

go 1.26

require github.com/Pi-in-Go/PiG/extensions/sdk v0.0.0

replace github.com/Pi-in-Go/PiG/extensions/sdk => %s
`

// quitProbeGo is quitProbeNode written with the Go extension SDK.
const quitProbeGo = `package providerabortgo

import (
	"os"
	"time"

	sdk "github.com/Pi-in-Go/PiG/extensions/sdk"
)

func Extension() *sdk.Extension {
	ext := sdk.New("provider-abort-go")
	models := []any{}
	for _, id := range []string{"author-error", "author-ignores", "author-never"} {
		models = append(models, map[string]any{"id": id, "name": id, "api": "abort-probe-api", "provider": "abort-probe", "baseUrl": "http://localhost:0", "reasoning": false, "input": []string{"text"}, "cost": map[string]any{"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0}, "contextWindow": 128000, "maxTokens": 4096})
	}
	ext.RegisterProvider("abort-probe", sdk.ProviderConfig{"baseUrl": "http://localhost:0", "apiKey": "unused", "api": "abort-probe-api", "models": models, "streamSimple": streamProbe})
	return ext
}

func streamProbe(ctx sdk.Context, model, request, _ map[string]any) (*sdk.ModelEventStream, error) {
	id, _ := model["id"].(string)
	cost := map[string]any{"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0, "total": 0}
	output := map[string]any{"role": "assistant", "content": []any{}, "api": model["api"], "provider": model["provider"], "model": id, "usage": map[string]any{"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0, "totalTokens": 0, "cost": cost}, "stopReason": "stop", "timestamp": time.Now().UnixMilli()}
	block := map[string]any{"type": "text", "text": ""}
	stream := sdk.CreateAssistantMessageEventStream()
	delta := func(piece string) {
		text, _ := block["text"].(string)
		block["text"] = text + piece
		stream.Push(map[string]any{"type": "text_delta", "contentIndex": 0, "delta": piece, "partial": output})
	}
	go func() {
		stream.Push(map[string]any{"type": "start", "partial": output})
		output["content"] = []any{block}
		stream.Push(map[string]any{"type": "text_start", "contentIndex": 0, "partial": output})
		delta("alpha ")
		time.Sleep(5 * time.Millisecond)
		delta("beta ")
		<-ctx.Done()
		_ = os.WriteFile("@SEEN@", []byte("abort"), 0o600)
		switch id {
		case "author-error":
			output["stopReason"] = "aborted"
			output["errorMessage"] = "the author saw the abort"
			stream.Push(map[string]any{"type": "error", "reason": "aborted", "error": output})
		case "author-ignores":
			time.Sleep(300 * time.Millisecond)
			delta("gamma ")
			stream.Push(map[string]any{"type": "text_end", "contentIndex": 0, "content": block["text"], "partial": output})
			stream.Push(map[string]any{"type": "done", "reason": "stop", "message": output})
		}
	}()
	return stream, nil
}
`

// quitProbeTimerSibling is a second Node extension that holds a timer from the moment it is loaded.
const quitProbeTimerSibling = `export default function (pi) {
  setInterval(() => {}, 1 << 30);
  pi.registerCommand("timer-sibling", { description: "nothing", handler: async () => {} });
}
`

// quitProbeIdleGo is a Go extension that registers nothing and does nothing.
const quitProbeIdleGo = `package idlego

import sdk "github.com/Pi-in-Go/PiG/extensions/sdk"

func Extension() *sdk.Extension { return sdk.New("idle-go") }
`

// quitPane is one pig in interactive mode in the pane of a tmux server of its own. The pane stays when its program exits, so the exit status can be read.
type quitPane struct {
	t      *testing.T
	socket string
	stderr string
	// exit is the file in which the pane's shell writes pig's exit status; pig is the process ID of pig once pid has read it.
	exit string
	pig  int
}

func startQuitPane(t *testing.T, cwd, stderr string, env []string, argv ...string) *quitPane {
	t.Helper()
	dir := testenv.ShortTempDir(t, "pig-quit-")
	p := &quitPane{t: t, socket: filepath.Join(dir, "tmux"), stderr: stderr, exit: filepath.Join(dir, "exit-status")}
	// pig runs as the child of a shell that records its exit status as a user's shell sees it: 128 plus the signal's number when a signal ended pig. tmux's own status of
	// the pane is not read: tmux marks a pane dead when its terminal closes, and that can be long before it has collected the status of the pane's process (current
	// behavior of tmux, seen for Pi and for pig alike). After pig exited the shell prints quitExitedMark on the terminal, which ends what pig wrote. The shell traps SIGINT so that a ctrl+c at the stopped TUI, which the terminal sends to it too, does not end it.
	script := "trap : INT\nTERM=xterm-256color"
	for _, arg := range argv {
		script += " " + quitShellQuote(arg)
	}
	script += " 2>" + quitShellQuote(stderr) + "\necho $? > " + quitShellQuote(p.exit+".tmp") + "\nmv " + quitShellQuote(p.exit+".tmp") + " " + quitShellQuote(p.exit) + "\nprintf " + quitExitedMark + "\n"
	runner := filepath.Join(dir, "run.sh")
	if err := os.WriteFile(runner, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	command := "exec sh " + quitShellQuote(runner)
	args := []string{"new-session", "-d", "-s", "keeper", "sleep 100000", ";", "set-option", "-g", "remain-on-exit", "on", ";", "new-session", "-d", "-s", "pig", "-x", "100", "-y", "32", "-c", cwd}
	// The color level of pig (chalk's) reads FORCE_COLOR, CI and the terminal's own variables, which the pane would inherit from whoever runs the test; the quit rows
	// match bytes, so the pane pins the level to zero (see quitBytesAfterStop).
	args = append(args, "-e", "FORCE_COLOR=0")
	for _, assignment := range env {
		args = append(args, "-e", assignment)
	}
	if out, err := p.tmux(append(args, command)...); err != nil {
		t.Fatalf("tmux: %v\n%s", err, out)
	}
	t.Cleanup(func() {
		if out, err := p.tmux("list-panes", "-t", "pig", "-F", "#{pane_dead} #{pane_pid}"); err == nil {
			if fields := strings.Fields(out); len(fields) == 2 && fields[0] == "0" {
				if pid, err := strconv.Atoi(fields[1]); err == nil {
					killProcessTree(pid)
				}
			}
		}
		_, _ = p.tmux("kill-server")
	})
	return p
}

// quitExitedMark is what the pane's shell prints on the terminal once pig has exited.
const quitExitedMark = "PIG-HAS-EXITED"

// quitShellQuote quotes arg for sh.
func quitShellQuote(arg string) string { return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'" }

// killProcessTree kills pid and every descendant of it.
func killProcessTree(pid int) {
	for _, child := range childProcesses(pid) {
		killProcessTree(child)
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
}

// descendantProcesses lists every descendant of pid.
func descendantProcesses(pid int) []int {
	var all []int
	for _, child := range childProcesses(pid) {
		all = append(append(all, child), descendantProcesses(child)...)
	}
	return all
}

// processState describes a process for a failure message: its state, its parent and its threads, from /proc.
func processState(pid int) string {
	status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return fmt.Sprintf("process %d: gone", pid)
	}
	var lines []string
	for line := range strings.SplitSeq(string(status), "\n") {
		if strings.HasPrefix(line, "State:") || strings.HasPrefix(line, "PPid:") || strings.HasPrefix(line, "Threads:") {
			lines = append(lines, strings.Join(strings.Fields(line), " "))
		}
	}
	return fmt.Sprintf("process %d: %s", pid, strings.Join(lines, "; "))
}

func (p *quitPane) tmux(args ...string) (string, error) {
	out, err := exec.Command("tmux", append([]string{"-S", p.socket, "-f", "/dev/null"}, args...)...).CombinedOutput()
	return string(out), err
}

func (p *quitPane) must(args ...string) string {
	p.t.Helper()
	out, err := p.tmux(args...)
	if err != nil {
		p.t.Fatalf("tmux %v: %v\n%s", args, err, out)
	}
	return out
}

func (p *quitPane) screen() string { return p.must("capture-pane", "-p", "-t", "pig") }

// keys sends named keys (C-c, Escape, Enter); text sends literal text.
func (p *quitPane) keys(names ...string) {
	p.must(append([]string{"send-keys", "-t", "pig"}, names...)...)
}
func (p *quitPane) text(literal string) { p.must("send-keys", "-t", "pig", "-l", literal) }

// pid is the process ID of pig: the child of the pane's shell.
func (p *quitPane) pid() int {
	p.t.Helper()
	shell, err := strconv.Atoi(strings.TrimSpace(p.must("list-panes", "-t", "pig", "-F", "#{pane_pid}")))
	if err != nil {
		p.t.Fatal(err)
	}
	p.await("pig under the pane's shell", func() bool {
		if children := childProcesses(shell); len(children) > 0 {
			p.pig = children[0]
		}
		return p.pig != 0
	})
	return p.pig
}

// status reports whether pig has exited and the status its shell saw: pig's exit status, or 128 plus the number of the signal that ended it.
func (p *quitPane) status() (int, bool) {
	p.t.Helper()
	data, err := os.ReadFile(p.exit)
	if err != nil {
		return 0, false
	}
	code, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		p.t.Fatal(err)
	}
	return code, true
}

// cooked reports whether the pane's terminal is in canonical mode, which pig restores when it stops its TUI.
func (p *quitPane) cooked() bool {
	p.t.Helper()
	tty, err := os.OpenFile(strings.TrimSpace(p.must("list-panes", "-t", "pig", "-F", "#{pane_tty}")), os.O_RDONLY|syscall.O_NOCTTY, 0)
	if err != nil {
		p.t.Fatal(err)
	}
	defer func() { _ = tty.Close() }()
	termios, err := unix.IoctlGetTermios(int(tty.Fd()), unix.TCGETS)
	if err != nil {
		p.t.Fatal(err)
	}
	return termios.Lflag&unix.ICANON != 0
}

// await polls until done reports true. The event decides when the wait ends; a hang fails after the test budget with the screen and pig's stderr.
func (p *quitPane) await(what string, done func() bool) {
	p.t.Helper()
	budget := testbudget.Wait(p.t)
	deadline := time.Now().Add(budget)
	for !done() {
		if time.Now().After(deadline) {
			stderr, _ := os.ReadFile(p.stderr)
			p.t.Fatalf("%s: not within %s\n--- pig ---\n%s\n--- screen ---\n%s\n--- stderr ---\n%s", what, budget, processState(p.pig), p.screen(), stderr)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// childProcesses lists the processes whose parent is pid, from /proc.
func childProcesses(pid int) []int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	var children []int
	for _, entry := range entries {
		child, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		stat, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "stat"))
		if err != nil {
			continue
		}
		// The fields after the command name, which is in parentheses and may hold spaces: state, then the parent's process ID.
		fields := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+1:]))
		if len(fields) > 1 && fields[1] == strconv.Itoa(pid) {
			children = append(children, child)
		}
	}
	return children
}

// quitProbeExtensions writes the probe of the author's kind below root and returns the -e arguments that load it.
func quitProbeExtensions(t *testing.T, root, author, seen string) []string {
	t.Helper()
	write := func(path, content string) string {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(strings.ReplaceAll(content, "@SEEN@", seen)), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	switch author {
	case "go":
		sdkDir, err := filepath.Abs(filepath.Join("..", "..", "extensions", "sdk"))
		if err != nil {
			t.Fatal(err)
		}
		source := filepath.Join(root, "provider-abort-go")
		write(filepath.Join(source, "go.mod"), fmt.Sprintf(quitProbeGoModule, sdkDir))
		write(filepath.Join(source, "extension.go"), quitProbeGo)
		return []string{"-e", source}
	case "node-packed":
		return []string{"-e", write(filepath.Join(root, "provider-abort.mjs"), quitProbeNode), "-e", write(filepath.Join(root, "provider-abort-sibling.mjs"), providerStreamAbortSibling)}
	case "node-packed-timer":
		return []string{"-e", write(filepath.Join(root, "provider-abort.mjs"), quitProbeNode), "-e", write(filepath.Join(root, "timer-sibling.mjs"), quitProbeTimerSibling)}
	case "node-and-idle-go":
		sdkDir, err := filepath.Abs(filepath.Join("..", "..", "extensions", "sdk"))
		if err != nil {
			t.Fatal(err)
		}
		source := filepath.Join(root, "idle-go")
		write(filepath.Join(source, "go.mod"), strings.Replace(fmt.Sprintf(quitProbeGoModule, sdkDir), "module provider-abort-go", "module idle-go", 1))
		write(filepath.Join(source, "extension.go"), quitProbeIdleGo)
		return []string{"-e", write(filepath.Join(root, "provider-abort.mjs"), quitProbeNode), "-e", source}
	case "node-shutdown-never":
		return []string{"-e", write(filepath.Join(root, "provider-abort.mjs"), quitProbeNode), "-e", write(filepath.Join(root, "shutdown-never.mjs"), quitProbeShutdownNever)}
	}
	return []string{"-e", write(filepath.Join(root, "provider-abort.mjs"), quitProbeNode)}
}

// quitPersisted is providerAbortMessage of each assistant message in the session files under sessions.
func quitPersisted(t *testing.T, sessions string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(sessions, "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	persisted := []string{}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
			var entry struct {
				Type    string         `json:"type"`
				Message map[string]any `json:"message"`
			}
			if json.Unmarshal([]byte(line), &entry) == nil && entry.Type == "message" && entry.Message["role"] == "assistant" {
				persisted = append(persisted, providerAbortMessage(entry.Message))
			}
		}
	}
	return persisted
}

// quitEventRecorder is a Node extension that appends the events of a turn's end and of the quit to the file @EVENTS@, one line each.
const quitEventRecorder = `import { appendFileSync } from "node:fs";
export default function (pi) {
  const log = (line) => appendFileSync("@EVENTS@", line + "\n");
  pi.on("message_end", (event) => { if (event.message?.role === "assistant") log("message_end " + event.message.stopReason); });
  for (const name of ["turn_end", "agent_end"]) pi.on(name, () => log(name));
  pi.on("agent_settled", async () => {
    await new Promise((resolve) => setTimeout(resolve, 1000));
    log("agent_settled");
  });
  pi.on("session_shutdown", async (event) => {
    await new Promise((resolve) => setTimeout(resolve, 200));
    log("session_shutdown " + event.reason);
  });
}
`

// quitBytesAfterStop is what pig writes to its terminal after the stop sequence of its TUI (it ends by turning bracketed paste off) at a quit by keys: the resume
// hint, after at most a title, and then the title, progress-off and cursor sequences of its exit. Nothing of the run that ends under the dispose is among them: no
// text, and no progress sequence before the hint (Pi's stop() turns the terminal progress off before the TUI stops, and its mode is unsubscribed from the run).
// The hint is plain because startQuitPane pins FORCE_COLOR=0 (chalk level 0): Pi prints it as chalk.dim, which adds the dim sequences at any nonzero level, and
// pig's chalk level follows Pi's, so without the pin the bytes depend on the environment of the test (CI set without a known CI provider gives level 0, a TTY under
// TERM=xterm-256color without CI gives level 2).
var quitBytesAfterStop = regexp.MustCompile(`^(\x1b\]0;[^\x07]*\x07)?To resume this session:\r\n[^\r\n]*\r\n(\x1b\]9;4;0\x07|\x1b\]0;[^\x07]*\x07|\x1b\[\?25h)*$`)

// TestInteractiveQuitDoesNotJoinAUsersBashCommand: the user quits while a `!` command runs. Pi's dispose awaits session.abort(), which aborts the agent's run and does not
// wait for a user's bash command (agent-session.ts abort), so the quit ends the process at once; pig's settle of the run for the quit does not join it either.
func TestInteractiveQuitDoesNotJoinAUsersBashCommand(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux is not on PATH:", err)
	}
	binary := buildPigBinaryForSignalTest(t)
	root := t.TempDir()
	agent, project, sessions := filepath.Join(root, "agent"), filepath.Join(root, "project"), filepath.Join(root, "sessions")
	if err := os.MkdirAll(project, 0o700); err != nil {
		t.Fatal(err)
	}
	seedFirstRunDone(t, agent)
	// No request is sent: the model only has to exist.
	models := `{"providers":{"localhold":{"baseUrl":"http://127.0.0.1:1/v1","api":"openai-completions","apiKey":"dummy","models":[{"id":"hold-model"}]}}}`
	if err := os.WriteFile(filepath.Join(agent, "models.json"), []byte(models), 0o600); err != nil {
		t.Fatal(err)
	}
	argv := []string{binary, "--no-extensions", "--model", "localhold/hold-model", "--session-dir", sessions}
	p := startQuitPane(t, project, filepath.Join(root, "stderr.log"), []string{"PIG_HOME=" + root, "PIG_CODING_AGENT_DIR=" + agent, "PI_CODING_AGENT_DIR=" + agent, "PIG_OFFLINE=1", "PI_OFFLINE=1"}, argv...)
	p.await("the model in the footer", func() bool { return strings.Contains(p.screen(), "hold-model") })
	pig := p.pid()
	p.text("!sleep 600")
	p.await("the typed command", func() bool { return strings.Contains(p.screen(), "sleep 600") })
	p.keys("Enter")
	var running []int
	p.await("the user's command running under pig", func() bool {
		running = descendantProcesses(pig)
		for _, pid := range running {
			if cmdline, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid)); err == nil && strings.HasPrefix(string(cmdline), "sleep\x00600") {
				return true
			}
		}
		return false
	})
	t.Cleanup(func() {
		for _, pid := range running {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})
	p.keys("C-d")
	status := 0
	p.await("pig's exit after ctrl-d while the user's command runs", func() bool {
		code, exited := p.status()
		status = code
		return exited
	})
	if status != 0 {
		t.Errorf("pig exited with status %d, want 0", status)
	}
}
