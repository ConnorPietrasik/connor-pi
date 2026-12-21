package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"testing"
)

// scopeProvider is an OpenAI-compatible endpoint that records the tool names of each request it receives.
type scopeProvider struct {
	mu      sync.Mutex
	offered [][]string
	// recorded receives after a request is recorded; its capacity of one coalesces wakeups for the one waiter.
	recorded chan struct{}
	server   *http.Server
	url      string
}

func newScopeProvider(t *testing.T) *scopeProvider {
	t.Helper()
	provider := &scopeProvider{recorded: make(chan struct{}, 1)}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	provider.url = "http://" + listener.Addr().String() + "/v1"
	provider.server = &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Tools []struct {
				Function struct {
					Name string `json:"name"`
				} `json:"function"`
			} `json:"tools"`
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		names := []string{}
		for _, tool := range body.Tools {
			names = append(names, tool.Function.Name)
		}
		provider.record(names)
		w.Header().Set("Content-Type", "text/event-stream")
		for _, choice := range []string{`{"delta":{"role":"assistant","content":"ok"},"finish_reason":null}`, `{"delta":{},"finish_reason":"stop"}`} {
			_, _ = fmt.Fprintf(w, "data: {\"id\":\"x\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"fake\",\"choices\":[{\"index\":0,%s]}\n\n", strings.TrimPrefix(choice, "{"))
		}
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	})}
	go func() { _ = provider.server.Serve(listener) }()
	t.Cleanup(func() { _ = provider.server.Close() })
	return provider
}

// record appends the tool names of one request and wakes the waiter.
func (p *scopeProvider) record(names []string) {
	p.mu.Lock()
	p.offered = append(p.offered, names)
	p.mu.Unlock()
	select {
	case p.recorded <- struct{}{}:
	default:
	}
}

func (p *scopeProvider) first() ([]string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.offered) == 0 {
		return nil, false
	}
	return p.offered[0], true
}

func (p *scopeProvider) requests() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.offered)
}

// terminalDriver runs pig on a terminal and owns the goroutine that reads the terminal. The reader never waits for the
// test: it appends what pig draws to the screen buffer, so pig never blocks on unread output, and close stops pig and
// joins the reader, so no reader outlives the test.
type terminalDriver struct {
	terminal io.Writer
	stop     func()
	mu       sync.Mutex
	screen   strings.Builder
	// drawn receives after the screen grows; its capacity of one coalesces wakeups for the one waiter.
	drawn chan struct{}
	// exited is closed when the reader returns, after the terminal reported an error or closed.
	exited chan struct{}
}

// startTerminalDriver starts cmd on a terminal (startPigOnTerminal) and starts reading it.
func startTerminalDriver(t *testing.T, cmd *exec.Cmd) *terminalDriver {
	t.Helper()
	terminal, stop := startPigOnTerminal(t, cmd)
	d := &terminalDriver{terminal: terminal, stop: stop, drawn: make(chan struct{}, 1), exited: make(chan struct{})}
	go d.read(terminal)
	return d
}

func (d *terminalDriver) read(terminal io.Reader) {
	defer close(d.exited)
	buf := make([]byte, 4096)
	for {
		n, err := terminal.Read(buf)
		if n > 0 {
			d.mu.Lock()
			d.screen.Write(buf[:n])
			d.mu.Unlock()
			select {
			case d.drawn <- struct{}{}:
			default:
			}
		}
		if err != nil {
			return
		}
	}
}

// close stops pig, releases the terminal, and returns once the reader has returned.
func (d *terminalDriver) close() {
	d.stop()
	<-d.exited
}

// send types text on the terminal.
func (d *terminalDriver) send(text string) { _, _ = io.WriteString(d.terminal, text) }

// shows reports whether the screen drawn since the last clear contains text.
func (d *terminalDriver) shows(text string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return strings.Contains(d.screen.String(), text)
}

// clear forgets the screen drawn so far.
func (d *terminalDriver) clear() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.screen.Reset()
}

// String returns the screen drawn since the last clear.
func (d *terminalDriver) String() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.screen.String()
}

// errTerminalClosed reports that pig's terminal closed, so pig exited, before the awaited event.
var errTerminalClosed = errors.New("pig exited")

// waitUntil returns nil once ready holds. It checks ready again whenever provider records a request or pig draws on
// terminal (nil when pig runs without one), and returns errTerminalClosed when the terminal closes first, or ctx's
// error when ctx ends first.
func waitUntil(ctx context.Context, provider *scopeProvider, terminal *terminalDriver, ready func() bool) error {
	var drawn, exited <-chan struct{}
	if terminal != nil {
		drawn, exited = terminal.drawn, terminal.exited
	}
	for !ready() {
		select {
		case <-provider.recorded:
		case <-drawn:
		case <-exited:
			if ready() {
				return nil
			}
			return errTerminalClosed
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}
