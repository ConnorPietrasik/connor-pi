//go:build linux

package cli

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// waitReplaceLog polls the fixture log until it holds at least n lines.
func waitReplaceLog(t *testing.T, path string, n int, what string) []string {
	t.Helper()
	deadline := time.Now().Add(testbudget.Wait(t))
	for {
		if data, err := os.ReadFile(path); err == nil && len(strings.Fields(string(data))) > 0 {
			if lines := strings.Split(strings.TrimSpace(string(data)), "\n"); len(lines) >= n {
				return replaceLogLines(t, path)
			}
		}
		if time.Now().After(deadline) {
			data, _ := os.ReadFile(path)
			t.Fatalf("interactive mode never logged %s (%d lines wanted); log:\n%s", what, n, data)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Pi's interactive mode runs /new, /resume, /clone and /fork through runtimeHost, so each builds the replacement Session and its extensions through the Session factory and rebinds once (setRebindSession). The extension processes are fresh instances: A to E below.
// interactivePig is one interactive pig process on a pseudo-terminal, started with the session-replace fixture.
type interactivePig struct {
	t      *testing.T
	master *os.File
	exited chan struct{}
	output *ptyOutput
	log    string
	// home is PIG_HOME and dir the startup working directory.
	home, dir string
	// cmd is the pig process, for a test that signals it.
	cmd *exec.Cmd
}

func startInteractivePigWith(t *testing.T, fixture string) *interactivePig {
	t.Helper()
	return startInteractivePigPrepared(t, fixture, nil)
}

// startInteractivePigPrepared is startInteractivePigWith with prepare run on the home (PIG_HOME) before the process starts, for a test that seeds the agent directory.
func startInteractivePigPrepared(t *testing.T, fixture string, prepare func(home string)) *interactivePig {
	t.Helper()
	return startInteractivePigOptions(t, fixture, interactivePigOptions{args: []string{"--model", "test-faux/faux-1"}, prepare: prepare})
}

// interactivePigOptions shapes one interactive pig process: args are the model flags it starts with, env extends the environment, and prepare runs on the home (PIG_HOME) before the process starts, for a test that seeds the agent directory.
type interactivePigOptions struct {
	args    []string
	env     []string
	prepare func(home string)
}

func startInteractivePigOptions(t *testing.T, fixture string, options interactivePigOptions) *interactivePig {
	t.Helper()
	binary := buildPigBinaryForSignalTest(t)
	// The home holds the Session cwds the resume picker prints; a t.TempDir name repeats the test name and, under a nested TMPDIR, pushes the Session name out of the 140-column picker.
	p := &interactivePig{t: t, log: filepath.Join(t.TempDir(), "replace.log"), output: &ptyOutput{}, home: shortTempDir(t), dir: t.TempDir()}
	home := p.home
	seedFirstRunDone(t, filepath.Join(home, "agent"))
	if options.prepare != nil {
		options.prepare(home)
	}
	master, slave := openPTY(t, 40, 140)
	p.master = master
	t.Cleanup(func() { _ = master.Close() })
	cmd := exec.Command(binary, append(slices.Clone(options.args), "-e", fixture, "--session-dir", filepath.Join(home, "sessions"))...)
	cmd.Dir = p.dir
	cmd.Env = append(append(os.Environ(), "PIG_HOME="+home, "PIG_CODING_AGENT_DIR="+filepath.Join(home, "agent"),
		"PIG_TEST_FAUX=1", "PIG_TEST_FAUX_SCENARIO=parity-basic", "PIG_TEST_REPLACE_LOG="+p.log, "TERM=xterm-256color"), options.env...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start pig: %v", err)
	}
	_ = slave.Close()
	p.cmd = cmd
	p.exited = make(chan struct{})
	go func() { _ = cmd.Wait(); close(p.exited) }()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-p.exited
	})
	go func() { _, _ = io.Copy(p.output, master) }()
	waitReplaceLog(t, p.log, 1, "session_start")
	return p
}

func (p *interactivePig) send(text string) {
	p.t.Helper()
	if _, err := p.master.WriteString(text); err != nil {
		p.t.Fatal(err)
	}
}

// command types a slash command and submits it once its autocomplete settled.
func (p *interactivePig) command(text string) {
	p.t.Helper()
	p.send(text)
	time.Sleep(200 * time.Millisecond)
	p.send("\r")
}

func (p *interactivePig) quit() {
	p.t.Helper()
	// A fork prefills the editor with the selected message once the replacement returned, a moment after its last extension event.
	time.Sleep(700 * time.Millisecond)
	p.command("\x15/quit")
	select {
	case <-p.exited:
	case <-time.After(testbudget.Wait(p.t)):
		p.t.Fatalf("/quit did not exit; screen tail: %q", tail(p.output.since(0), 1500))
	}
}

func tail(data []byte, n int) []byte {
	return data[max(0, len(data)-n):]
}
