package ai

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
)

// pi: packages/ai/src/api/llama-cpp-classify.ts:307, 316, 401 (await Promise.all([...]))

// Promise.all rejects with the first rejection in time and starts no abort: the siblings were issued already and run on under the caller's signal. runJoined keeps the siblings owned: it waits for them, and returns
// the first failure in time (not the first listed task's) with the caller's context untouched.
func TestRunJoinedLetsSiblingsRunToCompletionAfterAFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		early, late := errors.New("early"), errors.New("late")
		release := make(chan struct{})
		var siblingContextErr error
		var siblingFinished bool
		done := make(chan error, 1)
		go func() {
			done <- runJoined(t.Context(),
				func(ctx context.Context) error {
					<-release
					siblingContextErr = ctx.Err()
					siblingFinished = true
					return late
				},
				func(context.Context) error { return early },
			)
		}()
		// The failing task is done and the sibling still waits: nothing may have cancelled it or returned yet.
		synctest.Wait()
		select {
		case err := <-done:
			t.Fatalf("runJoined returned %v while a sibling was still running", err)
		default:
		}
		close(release)
		err := <-done
		if !siblingFinished || siblingContextErr != nil {
			t.Errorf("sibling finished=%v context error=%v; it must run to completion under the caller's context", siblingFinished, siblingContextErr)
		}
		if !errors.Is(err, early) {
			t.Errorf("runJoined = %v, want the first failure in time %v", err, early)
		}
	})
}
