package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The tests in this file and in docs_go_hot_reload_test.go run what two documentation pages teach: event-bus.md
// (extensions in different languages that call each other through pi.events) and go-hot-reload.md (an edited Go
// extension and /reload). They take each page's complete extensions out of its code fences and load them in the real binary.
// An example that a page breaks fails here. The pages are the shipped bundle's, internal/pigdocs/content.

const (
	docsEventBusPagePath    = "../../internal/pigdocs/content/event-bus.md"
	docsGoHotReloadPagePath = "../../internal/pigdocs/content/go-hot-reload.md"
)

var (
	docsHeroFence       = regexp.MustCompile("(?ms)^```(?:go|js|python)\n(.*?)\n```$")
	docsHeroExampleName = regexp.MustCompile(`^(?://|#) ([a-z./-]+): `)
)

// docsHeroExamples returns the page at pagePath and its complete extensions by the file name their first line gives.
func docsHeroExamples(t *testing.T, pagePath string, names ...string) (page string, examples map[string]string) {
	t.Helper()
	raw, err := os.ReadFile(pagePath)
	if err != nil {
		t.Fatal(err)
	}
	page, examples = string(raw), map[string]string{}
	for _, m := range docsHeroFence.FindAllStringSubmatch(page, -1) {
		if name := docsHeroExampleName.FindStringSubmatch(m[1]); name != nil {
			examples[name[1]] = m[1] + "\n"
		}
	}
	for _, name := range names {
		if examples[name] == "" {
			t.Fatalf("%s has no code fence whose first line names %s", pagePath, name)
		}
	}
	return page, examples
}

// docsHeroGoExtension creates a Go extension as the pages tell the reader to: `pig extension init <name> --lang go` in dir, then
// extension.go replaced with source. It returns the extension's directory.
func docsHeroGoExtension(t *testing.T, binary string, env []string, dir, name, source string) string {
	t.Helper()
	cmd := exec.Command(binary, "extension", "init", name, "--lang", "go")
	cmd.Dir, cmd.Env = dir, append(os.Environ(), env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("pig extension init %s --lang go: %v\n%s", name, err, out)
	}
	extension := filepath.Join(dir, name)
	if err := os.WriteFile(filepath.Join(extension, "extension.go"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	return extension
}

// docsHeroCommand runs a slash command in an RPC session and returns the notifications the session wrote before the command's
// response, each as "<level>: <message>".
func docsHeroCommand(t *testing.T, session *rpcLines, id, command string) []string {
	t.Helper()
	line, err := json.Marshal(map[string]string{"id": id, "type": "prompt", "message": command})
	if err != nil {
		t.Fatal(err)
	}
	session.send(string(line))
	notes := []string{}
	_, response := session.until("the response to "+command, func(record map[string]any) bool {
		if record["type"] == "extension_ui_request" && record["method"] == "notify" {
			level, _ := record["notifyType"].(string)
			message, _ := record["message"].(string)
			notes = append(notes, level+": "+message)
		}
		return record["type"] == "response" && record["id"] == id
	})
	if response["success"] != true {
		t.Fatalf("%s was refused: %v", command, response)
	}
	return notes
}

// stalledStderrPipe is the stderr of a child process that a test can stall: stall fills the pipe, so the child's next write to its stderr blocks until the reader runs again; release starts it after a delay. finish waits for the reader to reach the end of the pipe. What the child wrote reaches out. The write end is the child's stderr, so exec has put it in blocking mode and a deadline cannot bound a write: the filler is a goroutine of one-byte writes, and the pipe is full when it makes no more progress.
type stalledStderrPipe struct {
	t        *testing.T
	r, w     *os.File
	out      *lockedBuffer
	resume   chan struct{}
	done     chan struct{}
	resumed  sync.Once
	fillStop atomic.Bool
	fillDone sync.WaitGroup
	filled   atomic.Int64
}

// stall fills the pipe to its capacity while the reader is parked on p.resume.
func (p *stalledStderrPipe) stall() {
	p.t.Helper()
	p.fillDone.Go(func() {
		chunk := make([]byte, 4096)
		for i := range chunk {
			chunk[i] = '.'
		}
		for !p.fillStop.Load() {
			if _, err := p.w.Write(chunk); err != nil {
				return
			}
			p.filled.Add(int64(len(chunk)))
		}
	})
	// Full: three checks in a row see no progress.
	for last, still := int64(-1), 0; still < 3; {
		time.Sleep(100 * time.Millisecond)
		if now := p.filled.Load(); now == last {
			still++
		} else {
			last, still = now, 0
		}
	}
}

// release lets the reader run after delay.
func (p *stalledStderrPipe) release(delay time.Duration) {
	time.AfterFunc(delay, func() { p.resumed.Do(func() { close(p.resume) }) })
}

// stopFilling ends the filler, which needs the reader to run for the write it is blocked in.
func (p *stalledStderrPipe) stopFilling() {
	p.fillStop.Store(true)
	p.fillDone.Wait()
}

func (p *stalledStderrPipe) finish() {
	p.t.Helper()
	p.stopFilling()
	_ = p.w.Close()
	<-p.done
}
