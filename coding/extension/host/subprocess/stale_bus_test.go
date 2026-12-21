package subprocess

import (
	"testing"
)

func TestStaleHostServesBusReleaseOnlyWithARegistry(t *testing.T) {
	for _, shared := range []bool{true, false} {
		h := NewHostWithConfigRoot(t.TempDir(), t.TempDir())
		if shared {
			h.ShareCells(NewCellRegistry())
		}
		h.Invalidate("stale")
		conn, peer := startedPipeConn(t, "member")
		me := withConn(&managedExt{config: ExtConfig{Name: "member"}, host: h}, conn)
		for _, call := range []*CallPayload{
			{Method: callXrefHello, Args: []byte(`{"realm":"realm-a"}`)},
			{Method: callEventsOff, Args: []byte(`{"handlerId":"h"}`)},
		} {
			h.runCall(me, conn, "id", call, nil)
			env := readFramed(t, peer)
			refused := env.CallResult != nil && env.CallResult.Error != nil && env.CallResult.Error.Message == "stale"
			if refused == shared {
				t.Errorf("shared=%v %s reply = %+v", shared, call.Method, env.CallResult)
			}
		}
	}
}
