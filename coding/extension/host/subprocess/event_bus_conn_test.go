package subprocess

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// startedPipeConn returns a started Conn and the extension side of its pipe.
func startedPipeConn(t *testing.T, name string) (*Conn, net.Conn) {
	t.Helper()
	hostSide, extSide := net.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	conn := NewConn(name, hostSide)
	conn.Start(ctx)
	t.Cleanup(func() {
		cancel()
		_ = extSide.Close()
		<-conn.Done()
	})
	return conn, extSide
}

func TestHostCallAnswersOnDeliveringConn(t *testing.T) {
	h := NewHostWithConfigRoot(t.TempDir(), t.TempDir())
	delivering, deliveringPeer := startedPipeConn(t, "delivering")
	replacement, replacementPeer := startedPipeConn(t, "replacement")
	me := withConn(&managedExt{config: ExtConfig{Name: "caller"}, host: h}, delivering)

	h.runCall(me, delivering, "hello", &CallPayload{Method: callXrefHello, Args: []byte(`{"realm":"realm-a"}`)}, nil)
	if env := readFramed(t, deliveringPeer); env.Type != MsgCallResult || env.ID != "hello" || env.CallResult == nil || env.CallResult.Error != nil {
		t.Fatalf("xref.hello reply = %+v", env)
	}

	h.mu.Lock()
	me.setConnLocked(replacement)
	h.mu.Unlock()

	h.runCall(me, delivering, "on", &CallPayload{Method: callEventsOn, Args: []byte(`{"channel":"c","handlerId":"h"}`)}, nil)
	env := readFramed(t, deliveringPeer)
	if env.Type != MsgCallResult || env.ID != "on" || env.CallResult == nil || env.CallResult.Error != nil {
		t.Fatalf("events.on reply on the delivering connection = %+v", env)
	}
	h.eventBus.mu.Lock()
	listener := h.eventBus.handlers[busHandlerKey{"realm-a", "h"}]
	h.eventBus.mu.Unlock()
	if listener == nil || listener.conn != delivering {
		t.Fatalf("listener = %+v, want it bound to the delivering connection", listener)
	}

	// The replacement's first frame is this sentinel, so it received no reply.
	if err := replacement.Send(&Envelope{Type: MsgNotify, Notify: &NotifyPayload{Method: "sentinel"}}); err != nil {
		t.Fatal(err)
	}
	if env := readFramed(t, replacementPeer); env.Type != MsgNotify || env.Notify == nil || env.Notify.Method != "sentinel" {
		t.Fatalf("replacement connection received %+v before the sentinel", env)
	}
}

// setConnLocked is the only store of managedExt.conn, and each call holds Host.mu, so a Host.mu holder observes a stable connection.
func TestManagedConnStoresHoldHostLock(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	calls := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		file, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				switch sel.Sel.Name {
				case "Store":
					if inner, ok := sel.X.(*ast.SelectorExpr); ok && inner.Sel.Name == "conn" && fn.Name.Name != "setConnLocked" {
						t.Errorf("%s: %s stores managedExt.conn outside setConnLocked", fset.Position(call.Pos()), fn.Name.Name)
					}
				case "setConnLocked":
					calls++
					if !hostLockHeldAt(fn.Body, call.Pos()) {
						t.Errorf("%s: %s calls setConnLocked without holding Host.mu", fset.Position(call.Pos()), fn.Name.Name)
					}
				}
				return true
			})
		}
	}
	if calls == 0 {
		t.Fatal("no setConnLocked call found")
	}
}

// hostLockHeldAt reports whether the last h.mu Lock or Unlock call in body before pos is a Lock.
func hostLockHeldAt(body *ast.BlockStmt, pos token.Pos) bool {
	held := false
	var last token.Pos
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || call.Pos() >= pos || call.Pos() < last {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || (sel.Sel.Name != "Lock" && sel.Sel.Name != "Unlock") {
			return true
		}
		mu, ok := sel.X.(*ast.SelectorExpr)
		if !ok || mu.Sel.Name != "mu" {
			return true
		}
		if host, ok := mu.X.(*ast.Ident); !ok || host.Name != "h" {
			return true
		}
		last = call.Pos()
		held = sel.Sel.Name == "Lock"
		return true
	})
	return held
}

func TestXrefCallUsesItsDeliveringConn(t *testing.T) {
	h := NewHostWithConfigRoot(t.TempDir(), t.TempDir())
	newClosedConn := func(name string) *Conn {
		hostSide, peer := net.Pipe()
		_ = peer.Close()
		t.Cleanup(func() { _ = hostSide.Close() })
		return NewConn(name, hostSide)
	}
	delivering, replacement := newClosedConn("delivering"), newClosedConn("replacement")
	me := withConn(&managedExt{config: ExtConfig{Name: "caller"}, host: h}, delivering)
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range 200 {
			next := delivering
			if i%2 == 0 {
				next = replacement
			}
			h.mu.Lock()
			me.setConnLocked(next)
			h.mu.Unlock()
		}
	})
	wg.Go(func() {
		for range 200 {
			_, _ = h.handleXrefCall(context.Background(), me, delivering, "call", &CallPayload{Method: callXrefOp, Args: []byte(`{"ref":{},"args":[]}`)})
			_, _ = h.handleXrefCall(context.Background(), me, delivering, "", &CallPayload{Method: callXrefHello, Args: []byte(`{"realm":""}`)})
		}
	})
	wg.Wait()
	if _, err := h.handleXrefCall(context.Background(), me, delivering, "", &CallPayload{Method: callXrefHello, Args: []byte(`{"realm":"realm-a"}`)}); err != nil {
		t.Fatal(err)
	}
	if got, other := h.xref.realmOf(delivering), h.xref.realmOf(replacement); got != "realm-a" || other != "" {
		t.Fatalf("realmOf(delivering) = %q, realmOf(replacement) = %q; want realm-a and none", got, other)
	}
}

// A host call keeps answering on the connection that delivered it when an adoption makes another connection current while its handler runs (transplanted from xproc-race-a's TestRunCallAnswersOnTheConnectionThatDeliveredIt).
func TestHostCallAnswersOnDeliveringConnDuringAdoption(t *testing.T) {
	h := NewHostWithConfigRoot(t.TempDir(), t.TempDir())
	delivering, deliveringPeer := startedPipeConn(t, "delivering")
	replacement, replacementPeer := startedPipeConn(t, "replacement")
	me := withConn(&managedExt{config: ExtConfig{Name: "member"}, host: h}, delivering)
	h.SetCallHandler(func(string, *CallPayload) (*CallResultPayload, error) {
		h.mu.Lock()
		me.setConnLocked(replacement)
		h.mu.Unlock()
		return &CallResultPayload{Result: []byte(`"answer"`)}, nil
	})
	h.runCall(me, delivering, "call-1", &CallPayload{Method: "custom"}, nil)
	if env := readFramed(t, deliveringPeer); env.Type != MsgCallResult || env.ID != "call-1" || env.CallResult == nil || string(env.CallResult.Result) != `"answer"` {
		t.Fatalf("delivering connection received %+v, want the call result", env)
	}
	// The replacement's first frame is this sentinel, so it received no reply.
	if err := replacement.Send(&Envelope{Type: MsgNotify, Notify: &NotifyPayload{Method: "sentinel"}}); err != nil {
		t.Fatal(err)
	}
	if env := readFramed(t, replacementPeer); env.Type != MsgNotify || env.Notify == nil || env.Notify.Method != "sentinel" {
		t.Fatalf("replacement connection received %+v before the sentinel", env)
	}
}

// Pi loader.ts:201-210,198-199: an extension's events.on subscription is retained by the runtime and is unsubscribed when the runtime is invalidated; events.off unsubscribes it once.
func TestHostEventBusListenerIsRetiredByRuntimeInvalidate(t *testing.T) {
	h := NewHostWithConfigRoot(t.TempDir(), t.TempDir())
	conn, peer := startedPipeConn(t, "listener")
	me := withConn(&managedExt{config: ExtConfig{Name: "listener"}, host: h}, conn)
	h.runCall(me, conn, "hello", &CallPayload{Method: callXrefHello, Args: []byte(`{"realm":"realm-a"}`)}, nil)
	readFramed(t, peer)
	for _, id := range []string{"kept", "dropped"} {
		h.runCall(me, conn, id, &CallPayload{Method: callEventsOn, Args: []byte(`{"channel":"c","handlerId":"` + id + `"}`)}, nil)
		if env := readFramed(t, peer); env.CallResult == nil || env.CallResult.Error != nil {
			t.Fatalf("events.on %s = %+v", id, env)
		}
	}
	h.runCall(me, conn, "off", &CallPayload{Method: callEventsOff, Args: []byte(`{"handlerId":"dropped"}`)}, nil)
	readFramed(t, peer)
	if h.eventBus.lookup(busHandlerKey{"realm-a", "dropped"}) != nil || h.eventBus.lookup(busHandlerKey{"realm-a", "kept"}) == nil {
		t.Fatal("events.off must remove only its own listener")
	}
	h.Runtime().Invalidate("reload")
	if h.eventBus.lookup(busHandlerKey{"realm-a", "kept"}) != nil {
		t.Fatal("runtime invalidate left the retained event-bus listener registered")
	}
}

// A closed connection's listeners leave the runtime's retained unsubscribes too (loader.ts:201-210 retains a subscription only until it is unsubscribed), so a host that outlives many reload generations does not keep each generation's listeners and connections.
func TestHostEventBusClosedConnectionForgetsRetainedSubscriptions(t *testing.T) {
	h := NewHostWithConfigRoot(t.TempDir(), t.TempDir())
	conn, peer := startedPipeConn(t, "listener")
	me := withConn(&managedExt{config: ExtConfig{Name: "listener"}, host: h}, conn)
	h.runCall(me, conn, "hello", &CallPayload{Method: callXrefHello, Args: []byte(`{"realm":"realm-a"}`)}, nil)
	readFramed(t, peer)
	h.runCall(me, conn, "on", &CallPayload{Method: callEventsOn, Args: []byte(`{"channel":"c","handlerId":"h1"}`)}, nil)
	if env := readFramed(t, peer); env.CallResult == nil || env.CallResult.Error != nil {
		t.Fatalf("events.on = %+v", env)
	}
	retained := func() int { return int(reflect.ValueOf(h.Runtime()).Elem().FieldByName("eventBusRetained").Int()) }
	if retained() != 1 {
		t.Fatalf("retained after events.on = %d, want 1", retained())
	}
	h.eventBus.closed(conn)
	if retained() != 0 {
		t.Fatalf("retained after the connection closed = %d, want 0", retained())
	}
}

// A retained unsubscribe removes only its own listener: once its connection closed, a later listener under the same realm and handler id stays registered.
func TestHostEventBusStaleUnsubscribeKeepsTheListenerThatReusedItsKey(t *testing.T) {
	h := NewHostWithConfigRoot(t.TempDir(), t.TempDir())
	conn, _ := startedPipeConn(t, "listener")
	stale := &busListener{conn: conn, realm: "realm-a", handlerID: "h1", channel: "c"}
	h.eventBus.add(stale)
	h.eventBus.closed(conn)
	current := &busListener{realm: "realm-a", handlerID: "h1", channel: "c"}
	h.eventBus.add(current)
	h.removeBusListener(context.Background(), stale)
	if h.eventBus.lookup(busHandlerKey{"realm-a", "h1"}) != current {
		t.Fatal("the stale listener's unsubscribe removed the listener that reused its key")
	}
}

// A routed emit settles when its listener realms report their microtask checkpoints. When the emitting realm exits while
// its settle call waits (a crashing Node realm), the emission is forgotten and a listener's later quiesce finds nothing, so
// closing the emitter must end that wait; it used to block its call goroutine forever (goroutineleak in CI test-subprocess).
func TestHostEventBusSettleReturnsWhenTheEmitterCloses(t *testing.T) {
	h := NewHostWithConfigRoot(t.TempDir(), t.TempDir())
	emitter, _ := startedPipeConn(t, "emitter")
	listener, listenerPeer := startedPipeConn(t, "listener")
	id, emission := h.eventBus.newEmission(emitter)
	h.eventBus.addPending(emission, listener, 1)
	settled := make(chan error, 1)
	go func() { settled <- h.eventBus.settle(context.Background(), id) }()
	if env := readFramed(t, listenerPeer); env.Notify == nil || env.Notify.Method != notifyEventsProceed {
		t.Fatalf("listener got %+v, want the proceed of a settle that now waits", env)
	}
	go func() { _, _ = io.Copy(io.Discard, listenerPeer) }()
	h.eventBus.closed(emitter)
	select {
	case <-settled:
	case <-time.After(5 * time.Second):
		t.Fatal("settle still waits after its emitter closed")
	}
}
