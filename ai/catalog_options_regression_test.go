package ai

import "testing"

func TestDefaultSupportsReasoningEffort(t *testing.T) {
	// No provider id or base URL implies a reasoning-effort policy; the
	// generic default allows it and a model's own compat can turn it off.
	if !*defaultOpenAICompletionsCompat().SupportsReasoningEffort {
		t.Fatal("default SupportsReasoningEffort = false, want true")
	}
	no := false
	if *getOpenAICompletionsCompat(&OpenAICompat{SupportsReasoningEffort: &no}).SupportsReasoningEffort {
		t.Fatal("explicit SupportsReasoningEffort=false did not win")
	}
}
