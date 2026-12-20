package subprocess

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

func readFramed(t *testing.T, r net.Conn) Envelope {
	t.Helper()
	env, err := tryReadFramed(r)
	if err != nil {
		t.Fatalf("read framed: %v", err)
	}
	return env
}

// tryReadFramed reads one framed envelope, returning an error instead of failing
// the test, for looping fake-extension goroutines that exit when the host closes
// the connection at cleanup.
func tryReadFramed(r net.Conn) (Envelope, error) {
	_ = r.SetReadDeadline(time.Now().Add(3 * time.Second))
	var l [4]byte
	if _, err := io.ReadFull(r, l[:]); err != nil {
		return Envelope{}, err
	}
	buf := make([]byte, binary.BigEndian.Uint32(l[:]))
	if _, err := io.ReadFull(r, buf); err != nil {
		return Envelope{}, err
	}
	var env Envelope
	if err := json.Unmarshal(buf, &env); err != nil {
		return Envelope{}, err
	}
	return env, nil
}

func writeFramed(t *testing.T, w net.Conn, env Envelope) {
	t.Helper()
	data, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var l [4]byte
	binary.BigEndian.PutUint32(l[:], uint32(len(data)))
	if _, err := w.Write(l[:]); err != nil {
		t.Fatalf("write len: %v", err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatalf("write payload: %v", err)
	}
}

// proxyRig wires a host-side Conn to a raw client net.Conn that a test
// drives as the extension side of the protocol.
type proxyRig struct {
	host   *Host
	me     *managedExt
	client net.Conn
}

func newProxyRig(t *testing.T) *proxyRig {
	t.Helper()
	serverConn, client := net.Pipe()

	ctx, cancel := context.WithCancel(context.Background())
	conn := NewConn("example-extension", serverConn)
	conn.Start(ctx)

	me := withConn(&managedExt{config: ExtConfig{Name: "example-extension"}}, conn)
	host := &Host{}

	t.Cleanup(func() {
		me.shuttingDown.Store(true)
		cancel()
		if err := client.Close(); err != nil {
			t.Errorf("close test peer: %v", err)
		}
		if err := conn.Close("test done"); err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, net.ErrClosed) && !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("close test host: %v", err)
		}
	})
	return &proxyRig{host: host, me: me, client: client}
}
