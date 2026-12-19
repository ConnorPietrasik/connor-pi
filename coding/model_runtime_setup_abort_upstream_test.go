package coding

import (
	"context"
	"errors"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

// A caller-owned provider whose id the runtime does not know is Pi's compat path (registerFauxProvider + compat.complete): no Models.getAuth runs, so the
// provider receives the aborted signal and reports stopReason "aborted", and that result in history does not poison the next request (pi-ai
// abort.test.ts:56-99; parity providers-faux-streaming/14-provider-immediate-abort).
func TestCancelledRequestToAnUnregisteredCallerProviderIsAborted(t *testing.T) {
	services, err := CreateAgentSessionServices(CreateAgentSessionServicesOptions{CWD: t.TempDir(), AgentDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(services.Close)
	faux := ai.NewFauxProvider(ai.FauxConfig{})
	faux.SetResponses([]ai.FauxResponseStep{ai.FauxStaticStep(ai.FauxResponse{Content: []ai.FauxContentBlock{ai.FauxText("ignored")}, StopReason: "stop"})})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	request := ai.Context{Messages: []ai.Message{ai.UserMessage{Content: ai.UserText("hello")}}}
	result := services.ModelRuntime().Complete(ctx, &ai.Model{ID: "faux-1", Provider: faux}, request, ai.StreamOptions{})
	if result.StopReason != ai.StopReasonAborted || len(result.Content) != 0 {
		t.Fatalf("stopReason=%q content=%v errorMessage=%q, want an empty aborted message", result.StopReason, result.Content, result.ErrorMessage)
	}
}

// AbortReason is signal.reason: Node's AbortError for a plain cancellation, still context.Canceled to errors.Is, and a cancellation cause's own error.
func TestAbortReasonIsTheSignalReason(t *testing.T) {
	if err := ai.AbortReason(t.Context()); err != nil {
		t.Fatalf("live context: %v", err)
	}
	plain, cancel := context.WithCancel(t.Context())
	cancel()
	if err := ai.AbortReason(plain); err == nil || err.Error() != "This operation was aborted" || !errors.Is(err, context.Canceled) {
		t.Fatalf("plain cancel: %v", err)
	}
	cause := errors.New("timeout reason")
	withCause, cancelCause := context.WithCancelCause(t.Context())
	cancelCause(cause)
	if err := ai.AbortReason(withCause); !errors.Is(err, cause) || err.Error() != "timeout reason" {
		t.Fatalf("cause: %v", err)
	}
}
