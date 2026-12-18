// SPDX-License-Identifier: MIT

package coding

import (
	"context"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
)

// unknownWindowUsage is the usage every scripted reply of these tests carries: 1010 tokens, over the threshold of a 2000-token window under
// the default reserve (a window of 0 is unknown, not exhausted: D660).
var unknownWindowUsage = ai.Usage{Input: 1000, Output: 10, TotalTokens: 1010}

// TestCheckCompactionDecisionUnknownWindow runs the post-reply decision on its own: a spy stands in for the admitted compaction, so the table
// states what the decision is for each window. A window of 0 or below is unknown and never reaches the threshold comparison, whatever the
// reply's usage; a known window is compared against it as Pi's shouldCompact does.
func TestCheckCompactionDecisionUnknownWindow(t *testing.T) {
	cases := []struct {
		name      string
		window    int
		usage     *ai.Usage
		wantCalls int
	}{
		{"window 0 with usage is unknown", 0, &unknownWindowUsage, 0},
		{"negative window with usage is unknown", -1, &unknownWindowUsage, 0},
		{"large negative window with usage is unknown", -1_000_000, &unknownWindowUsage, 0},
		{"window 0 without usage is unknown", 0, &ai.Usage{}, 0},
		{"known window below the usage threshold compacts", 2000, &unknownWindowUsage, 1},
		{"known window above the usage threshold does not", 1_000_000, &unknownWindowUsage, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			model := fakeModelWithProvider(&scriptedProvider{})
			model.Capabilities.ContextWindow = tc.window
			model.Capabilities.MaxOutputTokens = 8192
			s, err := NewSession(newTestServicesSmallKeep(t), SessionOptions{Model: model, NoSession: true})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := s.Close(); err != nil {
					t.Error(err)
				}
			})
			message := &agent.AssistantMessage{
				Role:       "assistant",
				Content:    []ai.AssistantContentBlock{ai.TextContent{Text: "4"}},
				Provider:   model.Provider.ID(),
				ModelID:    model.ID,
				StopReason: ai.StopReasonStop,
				Usage:      tc.usage,
				Timestamp:  time.Now().UnixMilli(),
			}
			// A window below 0 also makes Pi's overflow check (ai.IsContextOverflow, unchanged here) fire on any usage, so only the threshold
			// requests are counted: the guard is the threshold's.
			var reasons []string
			compact := func(_ context.Context, reason string, _ bool) (bool, error) {
				if reason == "threshold" {
					reasons = append(reasons, reason)
				}
				return false, nil
			}
			if _, err := s.checkCompactionDecision(t.Context(), message, false, compact); err != nil {
				t.Fatal(err)
			}
			if len(reasons) != tc.wantCalls {
				t.Fatalf("window %d: threshold compaction requested %d times (%v), want %d", tc.window, len(reasons), reasons, tc.wantCalls)
			}
			if tc.wantCalls == 1 && reasons[0] != "threshold" {
				t.Fatalf("reason = %q, want threshold", reasons[0])
			}
		})
	}
}
