package coding

import (
	"github.com/Pi-in-Go/PiG/ai"
	"testing"
)

func TestRuntimeKeepsSuppliedSessionManager(t *testing.T) {
	services := newTestServices(t)
	manager, err := NewInMemorySessionManager(services.CWD())
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := NewRuntime(RuntimeOptions{Services: services})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := runtime.Close(); err != nil {
			t.Error(err)
		}
	})
	session, err := runtime.New(SessionStartOptions{SessionManager: manager, Model: fakeModel(), ThinkingLevel: ai.ThinkingOff})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
	})
	if session.SessionManager() != manager || manager.IsPersisted() || manager.GetSessionFile() != nil {
		t.Fatalf("Runtime.New did not retain the supplied memory log: same=%v file=%v", session.SessionManager() == manager, manager.GetSessionFile())
	}
}
