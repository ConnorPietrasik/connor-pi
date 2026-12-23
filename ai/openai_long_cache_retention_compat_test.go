package ai

import "testing"

func TestOpenAICompletionsLongCacheRetentionDefaultAndOverride(t *testing.T) {
	yes, no := true, false
	for _, tc := range []struct {
		name     string
		override *bool
		want     bool
	}{
		{"default", nil, true},
		{"explicit true", &yes, true},
		{"explicit false", &no, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var model *OpenAICompat
			if tc.override != nil {
				model = &OpenAICompat{SupportsLongCacheRetention: tc.override}
			}
			resolved := getOpenAICompletionsCompat(model)
			if resolved.SupportsLongCacheRetention == nil || *resolved.SupportsLongCacheRetention != tc.want {
				t.Fatalf("resolved supportsLongCacheRetention = %v, want %v", resolved.SupportsLongCacheRetention, tc.want)
			}
			provider := NewOpenAIProvider(OpenAIConfig{APIKey: "k", Model: "m", Compat: model}).(*openAIProvider)
			if got := provider.supportsLongCacheRetention(); got != tc.want {
				t.Errorf("provider.supportsLongCacheRetention() = %v, want %v", got, tc.want)
			}
		})
	}
}
