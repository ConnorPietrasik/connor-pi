package subprocess

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"net"
	"sync/atomic"
	"testing"
	"testing/synctest"
)

// quitPeer is the connection of one extension process as the host holds it, with the test at the process's end.
type quitPeer struct {
	t      *testing.T
	conn   *Conn
	ext    net.Conn
	cancel context.CancelFunc
	done   chan struct{}
}

func newQuitPeer(t *testing.T, h *Host, name string) *quitPeer {
	t.Helper()
	hostSide, extSide := net.Pipe()
	ctx, cancel := context.WithCancel(t.Context())
	conn := NewConn(name, hostSide)
	conn.Start(ctx)
	me := withConn(&managedExt{config: ExtConfig{Name: name}, host: h}, conn)
	me.shuttingDown.Store(true)
	h.mu.Lock()
	h.exts[name] = me
	h.mu.Unlock()
	p := &quitPeer{t: t, conn: conn, ext: extSide, cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(p.done)
		h.handleIncoming(me, conn)
	}()
	go func() {
		buf := make([]byte, 1<<16)
		for {
			if _, err := extSide.Read(buf); err != nil {
				return
			}
		}
	}()
	return p
}

func (p *quitPeer) write(env Envelope) {
	p.t.Helper()
	data, err := json.Marshal(env)
	if err != nil {
		p.t.Fatal(err)
	}
	var length [4]byte
	binary.BigEndian.PutUint32(length[:], uint32(len(data)))
	if _, err := p.ext.Write(append(length[:], data...)); err != nil {
		p.t.Fatal(err)
	}
}

func (p *quitPeer) notify(method string) {
	p.t.Helper()
	p.write(Envelope{Type: MsgNotify, Notify: &NotifyPayload{Method: method}})
}

// request starts a host request on the connection, which the process answers with respond.
func (p *quitPeer) request(id string, payload RequestPayload) <-chan error {
	answered := make(chan error, 1)
	go func() {
		_, err := p.conn.request(p.t.Context(), &Envelope{Type: MsgRequest, ID: id, Request: &payload}, 0, id)
		answered <- err
	}()
	return answered
}

func (p *quitPeer) respond(id string) {
	p.t.Helper()
	p.write(Envelope{Type: MsgResponse, ID: id, Response: &ResponsePayload{}})
}

// end is the process's exit.
func (p *quitPeer) end() {
	p.cancel()
	_ = p.ext.Close()
	<-p.conn.Done()
	<-p.done
}

// quitDrainHost is a host whose drain handler counts its runs, after input ended.
func quitDrainHost(t *testing.T) (*Host, *atomic.Int32) {
	t.Helper()
	h := NewHostWithConfigRoot(t.TempDir(), t.TempDir())
	handled := new(atomic.Int32)
	h.SetRuntimeDrainHandler(func() { handled.Add(1) })
	return h, handled
}

func TestQuitDrainWaitsForANativeCommandInFlight(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, handled := quitDrainHost(t)
		silent, native := newQuitPeer(t, h, "silent"), newQuitPeer(t, h, "native")
		defer silent.end()
		defer native.end()
		answered := native.request("held", RequestPayload{Method: "command", Tool: "hold"})
		synctest.Wait()
		h.EndInput()
		silent.notify(notifyRuntimeDrained)
		synctest.Wait()
		if n := handled.Load(); n != 0 {
			t.Fatalf("the host acted %d times on the Node process's drained loop while a native runtime's command was in flight", n)
		}
		native.respond("held")
		synctest.Wait()
		if err := <-answered; err != nil {
			t.Fatalf("the native request: %v", err)
		}
		if n := handled.Load(); n != 1 {
			t.Fatalf("the host acted %d times once the native command had ended, want once", n)
		}
	})
}

func TestQuitYieldRunsOnlyTheHandlerOfBothKinds(t *testing.T) {
	h := NewHost(t.TempDir())
	both, loop := 0, 0
	h.SetRuntimeDrainHandler(func() { both++ })
	h.SetRuntimeLoopDrainHandler(func() { loop++ })
	h.applyRuntimeDrain(&managedExt{}, notifyRuntimeQuitYield)
	if both != 1 || loop != 0 {
		t.Fatalf("after a quit yield the handler of both kinds ran %d times and the handler of a drained loop %d times, want 1 and 0", both, loop)
	}
	h.applyRuntimeDrain(&managedExt{}, notifyRuntimeDrained)
	if both != 2 || loop != 1 {
		t.Fatalf("after a drained loop the handlers ran %d and %d times, want 2 and 1", both, loop)
	}
	h.applyRuntimeDrain(&managedExt{}, notifyRuntimeDrained)
	if both != 2 || loop != 1 {
		t.Fatalf("a second drained loop ran the handlers again (%d and %d times): the drained loop is handed over once", both, loop)
	}
}

// A handler of the run or of its settle tail in a runtime that reports no loop does not hold the quit. The dispose awaits the run itself, and RPC mode counts a
// settle-tail handler of such a runtime as waiting once input ended, because it may wait for the very shutdown to cancel it: a quit that waited for it would never
// end (TestRPCInputEndDuringGoSDKSettleTailHandlerShutsDown).
func TestQuitDrainDoesNotWaitForANativeSettleTailHandler(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, handled := quitDrainHost(t)
		silent, native := newQuitPeer(t, h, "silent"), newQuitPeer(t, h, "native")
		defer silent.end()
		defer native.end()
		answered := native.request("settled", RequestPayload{Method: "event", Event: "agent_settled"})
		synctest.Wait()
		h.EndInput()
		silent.notify(notifyRuntimeDrained)
		synctest.Wait()
		if n := handled.Load(); n != 1 {
			t.Fatalf("the host acted %d times while a native runtime's agent_settled handler was in flight, want once: the quit must not wait for it", n)
		}
		native.respond("settled")
		synctest.Wait()
		if err := <-answered; err != nil {
			t.Fatalf("the agent_settled request: %v", err)
		}
	})
}
