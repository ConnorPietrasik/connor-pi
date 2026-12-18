package cli

// pi: packages/coding-agent/src/core/provider-composer.ts

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

const unknownAPIRefusal = "No API provider registered for api: "

func unknownAPIListener(t *testing.T) (string, *atomic.Int32) {
	t.Helper()
	requests := &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		_, _ = io.Copy(io.Discard, request.Body)
		requests.Add(1)
		w.Header().Set("content-type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"listener says no"}}`))
	}))
	t.Cleanup(server.Close)
	return server.URL + "/v1", requests
}

// unknownAPIHome is one scratch home: every directory pig or Pi would read is inside it.
type unknownAPIHome struct{ root, agent, cwd string }

func newUnknownAPIHome(t *testing.T, models, settings, auth string) unknownAPIHome {
	t.Helper()
	root := shortTempDir(t)
	home := unknownAPIHome{root: root, agent: filepath.Join(root, "agent"), cwd: filepath.Join(root, "cwd")}
	for _, dir := range []string{home.agent, home.cwd, filepath.Join(root, "other")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	home.write(t, "models.json", models)
	if settings != "" {
		home.write(t, "settings.json", settings)
	}
	if auth != "" {
		home.write(t, "auth.json", auth)
	}
	return home
}

func (home unknownAPIHome) write(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(home.agent, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (home unknownAPIHome) command(ctx context.Context, bin string, extraEnv []string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, bin, append([]string{"--offline", "--no-extensions", "--no-skills", "--no-prompt-templates", "--no-context-files"}, args...)...)
	cmd.Dir = home.cwd
	other := filepath.Join(home.root, "other")
	cmd.Env = append(append(os.Environ(), "HOME="+home.root, "PIG_HOME="+home.agent, "PIG_CODING_AGENT_DIR="+home.agent, "PI_HOME="+other, "PI_CODING_AGENT_DIR="+other, "TERM=dumb"), extraEnv...)
	return cmd
}

func (home unknownAPIHome) run(t *testing.T, bin string, extraEnv []string, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testbudget.Wait(t))
	defer cancel()
	cmd := home.command(ctx, bin, extraEnv, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatalf("run pig: %v\nstderr: %s", err, stderr.String())
	}
	return stdout.String(), stderr.String(), code
}

func unknownAPIModels(baseURL, api string) string {
	return fmt.Sprintf(`{"providers":{"odd":{"baseUrl":%q,"apiKey":"k","api":%q,"models":[{"id":"m"}]}}}`, baseURL, api)
}

// JSON mode ends the turn with the refusal as the assistant error and exits 0, as Pi does.
func TestUnknownAPINameJSONModeSendsNothingAndReportsPiText(t *testing.T) {
	if testing.Short() {
		t.Skip("starts the pig binary")
	}
	t.Parallel()
	bin := buildPigBinaryForSignalTest(t)
	baseURL, requests := unknownAPIListener(t)
	home := newUnknownAPIHome(t, unknownAPIModels(baseURL, "nosuchapi"), "", "")
	stdout, stderr, code := home.run(t, bin, nil, "--no-session", "--model", "odd/m", "--mode", "json", "-p", "hello")
	message := unknownAPITurnEnd(t, strings.NewReader(stdout))
	if message.StopReason != "error" || message.ErrorMessage != unknownAPIRefusal+"nosuchapi" || message.API != "nosuchapi" {
		t.Errorf("turn_end message = %+v", message)
	}
	if code != 0 || requests.Load() != 0 {
		t.Errorf("exit = %d, requests = %d, want 0 and 0\nstderr: %s", code, requests.Load(), stderr)
	}
}

// A session written while the provider's api was known resumes onto the same model after models.json names an unknown api: the next
// prompt is refused and nothing is sent.
func TestUnknownAPINameResumedSessionSendsNothing(t *testing.T) {
	if testing.Short() {
		t.Skip("starts the pig binary")
	}
	t.Parallel()
	bin := buildPigBinaryForSignalTest(t)
	baseURL, requests := unknownAPIListener(t)
	home := newUnknownAPIHome(t, unknownAPIModels(baseURL, "openai-completions"), "", "")
	sessions := filepath.Join(home.root, "sessions")
	if _, stderr, code := home.run(t, bin, nil, "--session-dir", sessions, "--model", "odd/m", "-p", "hello"); code != 1 || requests.Load() != 1 {
		t.Fatalf("first run with the known api: exit %d, requests %d, stderr %q; want exit 1 after one request", code, requests.Load(), stderr)
	}
	home.write(t, "models.json", unknownAPIModels(baseURL, "nosuchapi"))
	stdout, stderr, code := home.run(t, bin, nil, "--session-dir", sessions, "-c", "-p", "again")
	if got, want := strings.TrimSpace(stderr), unknownAPIRefusal+"nosuchapi"; got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
	if code != 1 || stdout != "" || requests.Load() != 1 {
		t.Errorf("exit = %d, stdout = %q, requests = %d; want exit 1, no output and no request after the first run's", code, stdout, requests.Load())
	}
}

type unknownAPIMessage struct {
	API          string `json:"api"`
	StopReason   string `json:"stopReason"`
	ErrorMessage string `json:"errorMessage"`
}

func unknownAPITurnEnd(t *testing.T, output io.Reader) unknownAPIMessage {
	t.Helper()
	scanner := bufio.NewScanner(output)
	scanner.Buffer(make([]byte, 0, 1<<20), 64<<20)
	for scanner.Scan() {
		var event struct {
			Type    string            `json:"type"`
			Message unknownAPIMessage `json:"message"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &event); err == nil && event.Type == "turn_end" {
			return event.Message
		}
	}
	t.Fatalf("no turn_end event (%v)", scanner.Err())
	return unknownAPIMessage{}
}

// RPC: the prompt is accepted and its turn ends with stopReason "error" and Pi's text, for a model given at startup and for one selected by set_model.
func TestUnknownAPINameRPCSendsNothingAndReportsPiText(t *testing.T) {
	if testing.Short() {
		t.Skip("starts the pig binary")
	}
	bin := buildPigBinaryForSignalTest(t)
	for _, row := range []struct {
		name     string
		args     []string
		commands string
	}{
		{name: "startup-model", args: []string{"--model", "odd/m"}, commands: `{"id":"1","type":"prompt","message":"hello"}` + "\n"},
		{name: "set_model", commands: `{"id":"1","type":"set_model","provider":"odd","modelId":"m"}` + "\n" + `{"id":"2","type":"prompt","message":"hello"}` + "\n"},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			baseURL, requests := unknownAPIListener(t)
			home := newUnknownAPIHome(t, unknownAPIModels(baseURL, "nosuchapi"), "", "")
			ctx, cancel := context.WithTimeout(context.Background(), testbudget.Wait(t))
			defer cancel()
			cmd := home.command(ctx, bin, nil, append([]string{"--no-session", "--mode", "rpc"}, row.args...)...)
			stdin, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(stdin, row.commands); err != nil {
				t.Fatal(err)
			}
			message := unknownAPITurnEnd(t, stdout)
			_ = stdin.Close()
			_, _ = io.Copy(io.Discard, stdout)
			if err := cmd.Wait(); err != nil {
				t.Errorf("rpc exit: %v\nstderr: %s", err, stderr.String())
			}
			if message.StopReason != "error" || message.ErrorMessage != unknownAPIRefusal+"nosuchapi" || message.API != "nosuchapi" {
				t.Errorf("turn_end message = %+v", message)
			}
			if got := requests.Load(); got != 0 {
				t.Errorf("requests at the endpoint = %d, want 0", got)
			}
		})
	}
}
