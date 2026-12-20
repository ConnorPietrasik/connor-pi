package ai

import (
	"context"
	"errors"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// joinGate is a manual prompt that, once its context ends, stays inside the prompt until the test lets it return. A login that returns while the
// gate is closed has not joined its manual prompt.
type joinGate struct {
	onStart                         func(context.Context)
	started, ended, release         chan struct{}
	startOnce, endOnce, releaseOnce sync.Once
	returned                        atomic.Bool
}

func newJoinGate(t *testing.T, onStart func(context.Context)) *joinGate {
	gate := &joinGate{onStart: onStart, started: make(chan struct{}), ended: make(chan struct{}), release: make(chan struct{})}
	t.Cleanup(gate.open)
	return gate
}

func (gate *joinGate) open() { gate.releaseOnce.Do(func() { close(gate.release) }) }

func (gate *joinGate) prompt(ctx context.Context) (string, error) {
	gate.startOnce.Do(func() { close(gate.started) })
	if gate.onStart != nil {
		gate.onStart(ctx)
	}
	<-ctx.Done()
	gate.endOnce.Do(func() { close(gate.ended) })
	<-gate.release
	gate.returned.Store(true)
	return "", errors.New("manual prompt ended")
}

// joinProbeWaiter runs fn on a goroutine that blockedInManualPromptJoin can find by name.
func joinProbeWaiter(fn func(), done chan<- struct{}) {
	defer close(done)
	fn()
}

// blockedInManualPromptJoin reports whether the goroutine running joinProbeWaiter is parked on a channel receive inside WaitForCallbackOrManualInput.
func blockedInManualPromptJoin() bool {
	buf := make([]byte, 1<<16)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			buf = buf[:n]
			break
		}
		buf = make([]byte, 2*len(buf))
	}
	for goroutine := range strings.SplitSeq(string(buf), "\n\n") {
		header, _, _ := strings.Cut(goroutine, "\n")
		if strings.Contains(header, "[chan receive") && strings.Contains(goroutine, "joinProbeWaiter(") && strings.Contains(goroutine, "WaitForCallbackOrManualInput") {
			return true
		}
	}
	return false
}

// requireJoined waits until the prompt has seen its context end, then requires the wait under test to be parked joining it (not returned), and finally lets the prompt return.
func (gate *joinGate) requireJoined(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-gate.ended:
	case <-done:
		t.Fatal("the wait returned before the manual prompt's context ended")
	}
	for !blockedInManualPromptJoin() {
		select {
		case <-done:
			t.Fatal("the wait returned while the manual prompt had not returned")
		default:
			runtime.Gosched()
		}
	}
	gate.open()
	<-done
	if !gate.returned.Load() {
		t.Fatal("the wait returned before the manual prompt did")
	}
}

func getCallback(t *testing.T, ctx context.Context, target string) {
	// The page is awaited past the end of the login that its own callback ends, so the request outlives the prompt's context.
	request, err := http.NewRequestWithContext(context.WithoutCancel(ctx), http.MethodGet, target, nil)
	if err != nil {
		t.Error(err)
		return
	}
	response, err := oauthNativeClient.Do(request)
	if err != nil {
		t.Error(err)
		return
	}
	_ = response.Body.Close()
}

// callback-server.ts waitForCallbackOrManualInput aborts the manual prompt in finally. Go joins the prompt as well, so no prompt outlives its login: whatever
// ends the wait (the browser callback, the cancelled login), it returns only after the manual prompt has returned, and the prompt's own failure after that
// abort is not the wait's failure (manualError is read before the abort, and the abort only follows the return in upstream).
func TestWaitForCallbackOrManualInputReturnsOnlyAfterTheManualPromptReturned(t *testing.T) {
	type outcome struct {
		result OAuthCallbackOrManualInput[string]
		err    error
	}
	interaction := func(gate *joinGate) AuthInteraction {
		return AuthInteraction{Prompt: func(ctx context.Context, _ AuthPrompt) (string, error) { return gate.prompt(ctx) }}
	}
	t.Run("the browser callback wins", func(t *testing.T) {
		server := startTestCallbackServer(t, t.Context(), stringCallbackOptions(nil))
		gate := newJoinGate(t, func(ctx context.Context) {
			getCallback(t, ctx, oauthCallbackURL(t, server.RedirectURI, "code", "from-browser"))
		})
		var got outcome
		done := make(chan struct{})
		go joinProbeWaiter(func() {
			got.result, got.err = WaitForCallbackOrManualInput(t.Context(), interaction(gate), server, AuthManualCodePrompt{Message: "paste"})
		}, done)
		gate.requireJoined(t, done)
		if got.err != nil || got.result != (OAuthCallbackOrManualInput[string]{Callback: true, Value: "completed:from-browser"}) {
			t.Fatalf("result = %+v, err = %v", got.result, got.err)
		}
	})
	t.Run("the login is cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		server := startTestCallbackServer(t, ctx, stringCallbackOptions(nil))
		gate := newJoinGate(t, nil)
		var got outcome
		done := make(chan struct{})
		go joinProbeWaiter(func() {
			got.result, got.err = WaitForCallbackOrManualInput(ctx, interaction(gate), server, AuthManualCodePrompt{Message: "paste"})
		}, done)
		<-gate.started
		cancel()
		gate.requireJoined(t, done)
		if got.err == nil || got.err.Error() != "Login cancelled" {
			t.Fatalf("err = %v, want Login cancelled", got.err)
		}
	})
	// Without a callback server the manual prompt is the only thing awaited: the wait returns its answer, or its failure, and not before.
	for name, answer := range map[string]struct {
		input string
		err   error
	}{"an answer": {input: "pasted"}, "a failure": {err: errors.New("prompt failed")}} {
		t.Run("without a callback server "+name, func(t *testing.T) {
			started, release := make(chan struct{}), make(chan struct{})
			var got outcome
			done := make(chan struct{})
			go joinProbeWaiter(func() {
				got.result, got.err = WaitForCallbackOrManualInput[string](t.Context(), AuthInteraction{Prompt: func(context.Context, AuthPrompt) (string, error) {
					close(started)
					<-release
					return answer.input, answer.err
				}}, nil, AuthManualCodePrompt{Message: "paste"})
			}, done)
			<-started
			for !blockedInManualPromptJoin() {
				select {
				case <-done:
					t.Fatal("the wait returned before the manual prompt answered")
				default:
					runtime.Gosched()
				}
			}
			close(release)
			<-done
			if (answer.err == nil) != (got.err == nil) || (answer.err != nil && got.err.Error() != answer.err.Error()) || got.result.Input != answer.input || got.result.Callback {
				t.Fatalf("result = %+v, err = %v; want input %q, err %v", got.result, got.err, answer.input, answer.err)
			}
		})
	}
}

func TestPollDeviceCodeSleepCancelledByTheSignalIsLoginCancelledNotATimeout(t *testing.T) {
	for _, waitBeforeFirstPoll := range []bool{false, true} {
		name := "between polls"
		if waitBeforeFirstPoll {
			name = "before the first poll"
		}
		t.Run(name, func(t *testing.T) {
			now := 0.0
			previousNow, previousSleep := deviceCodeNow, deviceCodeSleep
			t.Cleanup(func() { deviceCodeNow, deviceCodeSleep = previousNow, previousSleep })
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			deviceCodeNow = func() float64 { return now }
			deviceCodeSleep = func(ctx context.Context, ms float64) error {
				now = 1e9
				cancel()
				return abortableDeviceSleepMs(ctx, ms)
			}
			polls := 0
			_, err := PollOAuthDeviceCodeFlow(ctx, DeviceCodePollOptions[string]{
				IntervalSeconds:     new(float64(5)),
				ExpiresInSeconds:    new(float64(30)),
				WaitBeforeFirstPoll: waitBeforeFirstPoll,
				Poll: func() (DeviceCodePollResult[string], error) {
					polls++
					return DeviceCodePollResult[string]{Status: DevicePollPending}, nil
				},
			})
			if err == nil || err.Error() != "Login cancelled" {
				t.Fatalf("err = %v, want Login cancelled", err)
			}
			if want := map[bool]int{false: 1, true: 0}[waitBeforeFirstPoll]; polls != want {
				t.Fatalf("polls = %d, want %d", polls, want)
			}
		})
	}
}

// abortableSleep resolves when the timer fires and rejects with the cancel message as soon as the signal aborts, however long the timer is.
func TestAbortableDeviceSleepSettlesWithTheTimerOrTheCancelMessage(t *testing.T) {
	if err := abortableDeviceSleepMs(t.Context(), 1); err != nil {
		t.Fatalf("a sleep that ran to its end = %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	settled := make(chan error, 1)
	go func() { settled <- abortableDeviceSleepMs(ctx, 3.6e6) }()
	cancel()
	if err := <-settled; err == nil || err.Error() != "Login cancelled" {
		t.Fatalf("a sleep cancelled while it waited = %v, want Login cancelled", err)
	}
	if err := abortableDeviceSleepMs(ctx, 3.6e6); err == nil || err.Error() != "Login cancelled" {
		t.Fatalf("a sleep on an aborted signal = %v, want Login cancelled", err)
	}
}

// retry.ts sleep rejects before it arms a timer when the signal is already aborted, whatever the delay: a timer that is already due does not win the race.
func TestRetrySleepOnAnAbortedSignalIsAlwaysAborted(t *testing.T) {
	for _, delay := range []time.Duration{-time.Second, 0, time.Nanosecond} {
		for range 200 {
			if err := sleepContext(canceledContext(), delay); !errors.Is(err, errRetrySleepAborted) {
				t.Fatalf("sleepContext(aborted, %v) = %v, want the Aborted error", delay, err)
			}
		}
	}
}
