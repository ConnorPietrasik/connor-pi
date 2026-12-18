package cli

import (
	"io"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// Pi rpc-mode.ts:786 awaits handleCommand even when its inner await already resolved. It cannot resume inside jsonl.ts:onData's synchronous line loop.
func TestRPCResponseTurnDefersAlreadyFulfilledAwait(t *testing.T) {
	var got []any
	write := func(response any) { got = append(got, response) }
	turn := &rpcResponseTurn{write: write}
	turn.Begin()
	turn.complete("cycle") // The async operation has already completed, not merely been started.
	if len(got) != 0 {
		t.Fatalf("awaited response escaped the input turn: %v", got)
	}
	write("abort-retry")
	turn.End()
	turn.complete("later")
	if want := []any{"abort-retry", "cycle", "later"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("responses=%v want=%v", got, want)
	}
}

// Node delivers each I/O completion from its own event-loop task and drains the microtask queue between tasks, so the microtasks a resumed await queues run before the next completion resumes. rpcAwaitWork queues its results as tasks (jsloop.Loop.Macrotask); two results already queued must not run in one batch.
// mutation-checked: draining every queued task at once answers [a1 b a2].
func TestRPCResponseTurnRunsEachTaskAfterThePreviousTasksMicrotasks(t *testing.T) {
	var got []any
	turn := &rpcResponseTurn{write: func(v any) { got = append(got, v) }}
	turn.Begin()
	turn.Macrotask(func() { turn.write("a1"); turn.complete("a2") })
	turn.Macrotask(func() { turn.write("b") })
	turn.End()
	if want := []any{"a1", "a2", "b"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("responses=%v want=%v", got, want)
	}
}

func TestRPCResponseTurnEvaluatesContinuationAfterAdmission(t *testing.T) {
	value := 1
	var got []any
	turn := &rpcResponseTurn{write: func(v any) { got = append(got, v) }}
	turn.Begin()
	turn.Microtask(func() { turn.complete(value) })
	value = 2
	turn.End()
	if !reflect.DeepEqual(got, []any{2}) {
		t.Fatalf("continuation observed pre-await state: %v", got)
	}
}

func TestRPCResponseTurnProtectsLaterInputAndDoesNotStrandCompletions(t *testing.T) {
	var got []any
	executor := &rpcResponseTurn{write: func(v any) { got = append(got, v) }}
	executor.Begin()
	executor.End()
	executor.Begin()
	var work sync.WaitGroup
	for i := range 100 {
		work.Go(func() { executor.complete(i) })
	}
	work.Wait() // Completion producers must not wait for this input callback to finish.
	if len(got) != 0 {
		t.Fatalf("completion ran inside later input callback: %v", got)
	}
	executor.End()
	if len(got) != 100 {
		t.Fatalf("lost completed operations: %d", len(got))
	}
	for i := range 100 {
		work.Go(func() { executor.complete(i) })
	}
	for range 100 {
		executor.Begin()
		executor.End()
	}
	work.Wait()
	executor.Begin()
	executor.End()
	if len(got) != 200 {
		t.Fatalf("stranded completion at idle handoff: %d", len(got))
	}
}

func TestRPCCycleAndAbortRetrySameInputCallback(t *testing.T) {
	home := t.TempDir()
	p := startRPCProcessAt(t, t.TempDir(), []string{"HOME=" + home, "PIG_HOME=" + home, "PIG_CODING_AGENT_DIR=" + filepath.Join(home, "agent"), "PIG_TEST_FAUX=1"}, "--offline", "--no-extensions", "--no-session", "--model", "test-faux/faux-1")
	// One pipe write is one small, complete input batch. Separate writes do not define a Node data-callback boundary.
	p.send(strings.Join([]string{
		`{"id":"models","type":"get_available_models"}`,
		`{"id":"levels","type":"get_available_thinking_levels"}`,
		`{"id":"cycle","type":"cycle_model"}`,
		`{"id":"abort-retry","type":"abort_retry"}`,
	}, "\n"))
	var ids []any
	p.await("all batch responses", func(record rpcRecord) bool {
		if record["type"] == "response" {
			if record["success"] != true {
				t.Fatal(record)
			}
			ids = append(ids, record["id"])
			if record["id"] == "cycle" && record["data"] != nil {
				t.Fatalf("single-model cycle=%#v", record)
			}
		}
		return len(ids) == 4
	})
	if want := []any{"models", "levels", "abort-retry", "cycle"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("response order=%v want=%v", ids, want)
	}
	p.closeAndWait("after the input batch")
}

func TestRPCCycleResponseDoesNotWaitForFutureInput(t *testing.T) {
	home := t.TempDir()
	p := startRPCProcessAt(t, t.TempDir(), []string{"PIG_HOME=" + home, "PIG_CODING_AGENT_DIR=" + filepath.Join(home, "agent"), "PIG_TEST_FAUX=1"}, "--offline", "--no-extensions", "--no-session", "--model", "test-faux/faux-1")
	p.send(`{"id":"cycle","type":"cycle_model"}`)
	p.await("cycle before any future input", func(r rpcRecord) bool { return isSuccessResponse(r, "cycle") })
	p.send(`{"id":"abort-retry","type":"abort_retry"}`)
	p.await("later abort_retry", func(r rpcRecord) bool { return isSuccessResponse(r, "abort-retry") })
	p.closeAndWait("after separate input turns")
}

func BenchmarkRPCResponseTurn(b *testing.B) {
	write := func(v any) { writeJSONLine(io.Discard, v) }
	b.ReportAllocs()
	for b.Loop() {
		turn := &rpcResponseTurn{write: write}
		turn.Begin()
		turn.complete(rpcSuccessNull(rpcStringID("cycle"), "cycle_model"))
		write(rpcSuccess(rpcStringID("abort-retry"), "abort_retry", nil))
		turn.End()
	}
}

// Node delivers the completion of work that ran elsewhere (set_model's auth check) as an event-loop task, after the
// microtasks that the input chunk's synchronous handlers queued. An idle executor runs it at once.
func TestRPCResponseTurnRunsTasksAfterQueuedMicrotasks(t *testing.T) {
	var got []any
	turn := &rpcResponseTurn{}
	turn.write = func(v any) { got = append(got, v) }
	turn.Begin()
	turn.Macrotask(func() { turn.write("set") })
	turn.complete("cycle")
	turn.End()
	turn.Macrotask(func() { turn.write("idle") })
	if want := []any{"cycle", "set", "idle"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("responses=%v want=%v", got, want)
	}
}
