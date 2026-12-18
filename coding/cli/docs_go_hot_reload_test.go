//go:build linux

package cli

import (
	"context"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"
)

// docsHeroANSI matches the terminal control sequences of a screen capture.
var docsHeroANSI = regexp.MustCompile(`\x1b\[[0-9;?<=>]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[@-_]`)

const (
	// docsHeroStartupNotice answers a slash command entered before the extensions have loaded. The command stays in the editor.
	docsHeroStartupNotice = "Startup is still in progress"
	// docsHeroReloading is the box /reload shows while it works, and docsHeroReloaded the line it ends with.
	docsHeroReloading = "Reloading keybindings, extensions, skills, prompts, themes, and context files..."
	docsHeroReloaded  = "Reloaded keybindings, extensions, skills, prompts, themes, and context files"
	// docsHeroBusy answers /reload while a response is running.
	docsHeroBusy = "Wait for the current response to finish before reloading."
)

// docsHeroTerminal is one interactive pig on a pseudo-terminal.
type docsHeroTerminal struct {
	t      *testing.T
	master *os.File
	output *ptyOutput
	exited chan struct{}
	budget time.Duration
}

// startDocsHeroTerminal starts pig interactively with args and waits until it shows its model.
func startDocsHeroTerminal(t *testing.T, binary, cwd string, env []string, args ...string) *docsHeroTerminal {
	t.Helper()
	master, slave := openPTY(t, 40, 160)
	ctx, cancel := context.WithCancel(t.Context())
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Dir, cmd.Env = cwd, append(os.Environ(), env...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	terminal := &docsHeroTerminal{t: t, master: master, output: &ptyOutput{}, exited: make(chan struct{}), budget: probeWait(t, 5*time.Minute)}
	go func() {
		buffer := make([]byte, 4096)
		for {
			n, err := master.Read(buffer)
			if n > 0 {
				_, _ = terminal.output.Write(buffer[:n])
			}
			if err != nil {
				return
			}
		}
	}()
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	_ = slave.Close()
	go func() { defer close(terminal.exited); _ = cmd.Wait() }()
	t.Cleanup(func() { cancel(); <-terminal.exited; _ = master.Close() })
	terminal.await(0, "", "faux-1")
	return terminal
}

// screen returns what the terminal was sent since mark, without control sequences.
func (s *docsHeroTerminal) screen(mark int) string {
	return docsHeroANSI.ReplaceAllString(string(s.output.since(mark)), "")
}

// send writes keys and returns the mark before them.
func (s *docsHeroTerminal) send(keys string) int {
	s.t.Helper()
	mark := s.output.mark()
	if _, err := s.master.WriteString(keys); err != nil {
		s.t.Fatal(err)
	}
	return mark
}

// await waits until the screen since mark shows one of texts, after the last occurrence of after when after is not
// empty, and returns that text. A repaint sends earlier lines of the chat again, so a text that an earlier step also
// printed is looked for only below the line that this step printed.
func (s *docsHeroTerminal) await(mark int, after string, texts ...string) string {
	s.t.Helper()
	started := time.Now()
	for {
		screen := s.screen(mark)
		rest, found := screen, after == ""
		if at := strings.LastIndex(screen, after); after != "" && at >= 0 {
			rest, found = screen[at+len(after):], true
		}
		for _, text := range texts {
			if found && strings.Contains(rest, text) {
				return text
			}
		}
		if time.Since(started) > s.budget {
			s.t.Fatalf("the screen did not show %q within %s:\n%s", texts, s.budget, screen)
		}
		select {
		case <-s.exited:
			s.t.Fatalf("pig exited before the screen showed %q:\n%s", texts, s.screen(0))
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// command enters a slash command and waits for one of texts. While startup refuses the command it stays in the editor,
// so Enter is pressed again.
func (s *docsHeroTerminal) command(line string, texts ...string) string {
	s.t.Helper()
	mark := s.send(line + "\r")
	for {
		got := s.await(mark, "", append([]string{docsHeroStartupNotice}, texts...)...)
		if got != docsHeroStartupNotice {
			return got
		}
		time.Sleep(200 * time.Millisecond)
		mark = s.send("\r")
	}
}

// reload enters /reload, again while a response that is ending refuses it, waits until the reload box is gone and one
// of ends is on the screen, and returns the screen of the reload.
func (s *docsHeroTerminal) reload(ends ...string) string {
	s.t.Helper()
	started := time.Now()
	mark := s.send("/reload\r")
	for s.await(mark, "", docsHeroReloading, docsHeroBusy) == docsHeroBusy {
		time.Sleep(300 * time.Millisecond)
		if strings.Contains(s.screen(mark), docsHeroReloading) {
			break
		}
		mark = s.send("/reload\r")
	}
	s.await(mark, docsHeroReloading, ends...)
	screen := s.screen(mark)
	s.t.Logf("/reload took %s; screen:\n%s", time.Since(started).Round(time.Millisecond), screen)
	return screen
}
