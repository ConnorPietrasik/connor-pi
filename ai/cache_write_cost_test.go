package ai

import (
	"context"
	"math"
	"testing"
)

func assertStreamCacheWriteCost(t *testing.T, stream *AssistantMessageEventStream, wantLong int, wantCost float64) {
	t.Helper()
	result := stream.Result()
	if result.StopReason != StopReasonStop || result.ErrorMessage != "" {
		t.Fatalf("stream failed: stop=%q error=%q", result.StopReason, result.ErrorMessage)
	}
	usage := result.Usage
	if usage.CacheWrite != 1_000_000 || usage.CacheWrite1h == nil || *usage.CacheWrite1h != wantLong {
		t.Fatalf("usage = %#v; want cacheWrite=1000000, cacheWrite1h=%d", usage, wantLong)
	}
	if math.Abs(usage.Cost.CacheWrite-wantCost) > 1e-10 {
		t.Fatalf("cache write cost = %.12f, want %.12f", usage.Cost.CacheWrite, wantCost)
	}
	if usage.Input != 100 || usage.Output != 5 || usage.CacheRead != 0 || usage.TotalTokens != 1_000_105 {
		t.Fatalf("usage = %#v; want input=100 output=5 cacheRead=0 total=1000105", usage)
	}
	var terminal AssistantMessageEvent
	for event := range stream.Events(context.Background()) {
		terminal = event
	}
	done, ok := terminal.(DoneEvent)
	if !ok || done.Message != result {
		t.Fatalf("terminal event = %#v, want DoneEvent with the priced result", terminal)
	}
}
