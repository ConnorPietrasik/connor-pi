package codingagent

// pi: packages/coding-agent/src/core/cache-warmer.ts

import (
	"context"
	"math"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
)

// Port of upstream test/cache-warmer.test.ts. testing/synctest supplies the
// fake clock vitest's fake timers provide upstream.

func cacheWarmingTestModel(t *testing.T, spec string, promptCache ai.ModelPromptCache) *ai.Model {
	t.Helper()
	generated, ok := ai.LookupModelExact(spec)
	if !ok {
		t.Fatalf("catalog has no %s", spec)
	}
	model := generated.ToModel()
	model.Capabilities = generated.ToCapabilities()
	model.PromptCache = promptCache
	return model
}

type cacheWarmingModels struct {
	adaptive, budget, openai, unknown *ai.Model
}

func newCacheWarmingModels(t *testing.T) cacheWarmingModels {
	adaptive := cacheWarmingTestModel(t, "anthropic/claude-opus-4-6", ai.ModelPromptCache{"short": 300, "long": 3600})
	unknown := *adaptive
	unknown.PromptCache = nil
	return cacheWarmingModels{
		adaptive: adaptive,
		budget:   cacheWarmingTestModel(t, "anthropic/claude-haiku-4-5", ai.ModelPromptCache{"short": 300, "long": 3600}),
		openai:   cacheWarmingTestModel(t, "openai/gpt-5", ai.ModelPromptCache{"short": 300, "long": 86_400}),
		unknown:  &unknown,
	}
}

var warmUsage = ai.Usage{Output: 1, CacheRead: 100, TotalTokens: 101, Cost: ai.UsageCost{CacheRead: 0.01, Total: 0.01}}

func warmResponse(model *ai.Model, stopReason ai.StopReason) *ai.AssistantMessage {
	return &ai.AssistantMessage{
		API: model.ProviderMeta.API, Provider: model.ProviderMeta.ProviderID, Model: model.ID,
		Usage: warmUsage, StopReason: stopReason,
	}
}

func finishedStream(message *ai.AssistantMessage) *ai.AssistantMessageEventStream {
	stream := ai.NewAssistantMessageEventStream()
	_ = stream.Push(ai.StartEvent{Partial: &ai.AssistantMessage{}})
	if message.StopReason == ai.StopReasonError || message.StopReason == ai.StopReasonAborted {
		_ = stream.Push(ai.ErrorEvent{Reason: message.StopReason, Error: message})
	} else {
		_ = stream.Push(ai.DoneEvent{Reason: message.StopReason, Message: message})
	}
	return stream
}

func branchWithPrompt(t *testing.T, promptTokens int) []SessionEntry {
	t.Helper()
	session := NewSession("branch", "/tmp")
	if _, err := session.AppendMessage(agent.AgentMessage{Assistant: &agent.AssistantMessage{
		Role: "assistant", Usage: &ai.Usage{Output: 10, CacheRead: promptTokens, TotalTokens: promptTokens + 10},
	}}); err != nil {
		t.Fatal(err)
	}
	return session.GetEntries()
}

type warmCall struct {
	ctx     context.Context
	model   *ai.Model
	options ai.StreamOptions
}

type fakeWarmRuntime struct {
	t        *testing.T
	warmer   *CacheWarmer
	session  *Session
	mu       sync.Mutex
	mode     CacheWarmingMode
	branch   []SessionEntry
	calls    []warmCall
	events   []CacheWarmingDecisionEvent
	appended []UsageEntry
	warmed   []UsageEntry
	result   func(*ai.Model) *ai.AssistantMessageEventStream
	decide   func(CacheWarmingDecisionEvent) CacheWarmingAction
	// appendGate runs before each usage entry is persisted.
	appendGate func()
}

func (f *fakeWarmRuntime) AppendUsage(kind, provider, model string, usage ai.Usage, note string) (UsageEntry, error) {
	if f.appendGate != nil {
		f.appendGate()
	}
	entry, err := f.session.AppendUsage(kind, provider, model, usage, note)
	f.mu.Lock()
	f.appended = append(f.appended, entry)
	f.mu.Unlock()
	return entry, err
}

func (f *fakeWarmRuntime) GetBranch(fromID ...string) []SessionEntry {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.branch
}

func (f *fakeWarmRuntime) setMode(mode CacheWarmingMode) {
	f.mu.Lock()
	f.mode = mode
	f.mu.Unlock()
}

func (f *fakeWarmRuntime) callCount() int {
	return len(f.snapshot().calls)
}

// fakeWarmRecord is a copy of what the fake runtime observed.
type fakeWarmRecord struct {
	calls    []warmCall
	events   []CacheWarmingDecisionEvent
	appended []UsageEntry
	warmed   []UsageEntry
}

func (f *fakeWarmRuntime) snapshot() fakeWarmRecord {
	f.mu.Lock()
	defer f.mu.Unlock()
	return fakeWarmRecord{
		calls:    append([]warmCall(nil), f.calls...),
		events:   append([]CacheWarmingDecisionEvent(nil), f.events...),
		appended: append([]UsageEntry(nil), f.appended...),
		warmed:   append([]UsageEntry(nil), f.warmed...),
	}
}

type fakeWarmOption func(*fakeWarmRuntime)

func withMode(mode CacheWarmingMode) fakeWarmOption {
	return func(f *fakeWarmRuntime) { f.mode = mode }
}

func withBranch(branch []SessionEntry) fakeWarmOption {
	return func(f *fakeWarmRuntime) { f.branch = branch }
}

func withDecide(decide func(CacheWarmingDecisionEvent) CacheWarmingAction) fakeWarmOption {
	return func(f *fakeWarmRuntime) { f.decide = decide }
}

func withAppendGate(gate func()) fakeWarmOption {
	return func(f *fakeWarmRuntime) { f.appendGate = gate }
}

func withResult(result func(*ai.Model) *ai.AssistantMessageEventStream) fakeWarmOption {
	return func(f *fakeWarmRuntime) { f.result = result }
}

func newFakeWarmRuntime(t *testing.T, options ...fakeWarmOption) *fakeWarmRuntime {
	f := &fakeWarmRuntime{t: t, mode: "idle", session: NewSession("usage", "/tmp")}
	for _, option := range options {
		option(f)
	}
	if f.branch == nil {
		f.branch = branchWithPrompt(t, 100_000)
	}
	stream := func(ctx context.Context, model *ai.Model, _ ai.TranscriptContext, options ai.StreamOptions) (*ai.AssistantMessageEventStream, error) {
		f.mu.Lock()
		f.calls = append(f.calls, warmCall{ctx, model, options})
		result := f.result
		f.mu.Unlock()
		if result != nil {
			return result(model), nil
		}
		return finishedStream(warmResponse(model, ai.StopReasonLength)), nil
	}
	getMode := func() CacheWarmingMode {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.mode
	}
	decide := func(_ context.Context, event CacheWarmingDecisionEvent) (CacheWarmingAction, error) {
		f.mu.Lock()
		f.events = append(f.events, event)
		decideFn := f.decide
		f.mu.Unlock()
		if decideFn != nil {
			return decideFn(event), nil
		}
		return event.Action, nil
	}
	f.warmer = NewCacheWarmer(stream, f, getMode, decide)
	f.warmer.SetOnWarmed(func(_ context.Context, entry UsageEntry) {
		f.mu.Lock()
		f.warmed = append(f.warmed, entry)
		f.mu.Unlock()
	})
	t.Cleanup(func() {
		f.warmer.Close()
		f.warmer.Wait()
	})
	return f
}

func warmRequest(model *ai.Model, options ai.StreamOptions) CacheWarmRequest {
	return CacheWarmRequest{Model: model, Context: ai.NormalizeContext(ai.Context{}), Options: options}
}

func alwaysCurrent() bool { return true }

// advance moves the fake clock and lets every woken refresh finish.
func advance(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

// stopTimerForTest mirrors vi.clearAllTimers: the run stays active but its
// scheduled refresh never fires.
func stopTimerForTest(w *CacheWarmer) *cacheWarmingRun {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.run.timer.Stop() {
		w.tasks.Done()
	}
	return w.run
}

func closeTo(got, want float64) bool { return math.Abs(got-want) < 0.5e-2 }

func equalBools(a, b []bool) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// .upstream/v0.87.1/packages/coding-agent/test/cache-warmer.test.ts:310
// Pi: packages/coding-agent/src/core/cache-warmer.ts:101 (CacheWarmingDecision.expectedSavings); packages/coding-agent/src/core/cache-warmer.ts:103 (CacheWarmingDecision.economicsAvailable); packages/coding-agent/src/core/cache-warmer.ts:105 (CacheWarmingDecision.action); packages/coding-agent/src/core/cache-warmer.ts:127 (CacheWarmingStatus.nextWarmAt); packages/coding-agent/src/core/cache-warmer.ts:128 (CacheWarmingStatus.decision); packages/coding-agent/src/core/cache-warmer.ts:93 (CacheWarmingDecision.phase); packages/coding-agent/src/core/cache-warmer.ts:95 (CacheWarmingDecision.warmCost); packages/coding-agent/src/core/cache-warmer.ts:97 (CacheWarmingDecision.missCost); packages/coding-agent/src/core/cache-warmer.ts:99 (CacheWarmingDecision.continuationProbability).
func TestCacheWarmingFormatsStatusAndUsageEntries(t *testing.T) {
	decision := &CacheWarmingDecision{
		Phase: "idle", WarmCost: 0.013, MissCost: 0.621, ContinuationProbability: 0.6,
		ExpectedSavings: 0.36, EconomicsAvailable: true, Action: CacheWarmingActionWarm,
	}
	if got, want := FormatCacheWarmingStatus(CacheWarmingStatus{State: "scheduled", NextWarmAt: 222_000, Decision: decision}, 0),
		"Decision in 3m 42s (60% continuation probability, expected savings $0.360 >= $0.050 -> warm)"; got != want {
		t.Fatalf("status = %q, want %q", got, want)
	}
	usage := warmUsage
	usage.Cost = ai.UsageCost{Input: 0.00004, Output: 0.00005, CacheRead: 0.02940725, Total: 0.02949725}
	entry, err := NewSession("format", "/tmp").AppendUsage("cache_warm", "anthropic", "claude-opus-4-6", usage, "extension override")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := FormatCacheWarmingUsage(entry.Usage.Cost.Total, entry.Note), "Cache warmed (extension override): $0.029497"; got != want {
		t.Fatalf("usage = %q, want %q", got, want)
	}
}
