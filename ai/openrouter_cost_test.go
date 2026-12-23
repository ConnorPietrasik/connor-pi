package ai

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
)

// Ports packages/ai/test/openrouter-cost.test.ts and the #9980 cases of openai-completions-provider-stream-event.test.ts and
// anthropic-sse-parsing.test.ts (Pi cae8d69e5, #10286).

func openRouterUsage() *Usage {
	return &Usage{Input: 1, Output: 1, TotalTokens: 2, Cost: UsageCost{Input: 0.25, Output: 0.75, Total: 1}}
}

func decodeOpenRouterAccounting(t *testing.T, raw string) openRouterUsageAccounting {
	t.Helper()
	var accounting openRouterUsageAccounting
	if err := json.Unmarshal([]byte(raw), &accounting); err != nil {
		t.Fatal(err)
	}
	return accounting
}

func TestIsOpenRouterModel(t *testing.T) {
	for _, tc := range []struct {
		provider, baseURL string
		want              bool
	}{
		{"openrouter", "https://example.com", true},
		{"openrouter-work", "https://openrouter.ai/api/v1", true},
		{"custom", "https://example.com/v1", false},
	} {
		if got := isOpenRouterModel(tc.provider, tc.baseURL); got != tc.want {
			t.Errorf("isOpenRouterModel(%q, %q) = %v, want %v", tc.provider, tc.baseURL, got, tc.want)
		}
	}
}

func TestApplyOpenRouterReportedCost(t *testing.T) {
	for _, tc := range []struct {
		name, accounting string
		want             float64
		fromProvider     bool
	}{
		{"uses OpenRouter's reported cost for non-BYOK requests", `{"cost":0,"is_byok":false,"cost_details":{"upstream_inference_cost":0,"upstream_inference_prompt_cost":0,"upstream_inference_completions_cost":0}}`, 0, true},
		{"adds the upstream inference cost for BYOK requests", `{"cost":0.1,"is_byok":true,"cost_details":{"upstream_inference_cost":0.9,"upstream_inference_prompt_cost":0.6,"upstream_inference_completions_cost":0.3}}`, 1, true},
		{"uses upstream cost components when OpenRouter omits their total", `{"cost":0.1,"is_byok":true,"cost_details":{"upstream_inference_cost":null,"upstream_inference_prompt_cost":0.6,"upstream_inference_completions_cost":0.3}}`, 1, true},
		// openrouter-cost.ts keeps the catalog estimate unless the accounting is complete and valid.
		{"null cost keeps the catalog total", `{"cost":null,"is_byok":false}`, 1, false},
		{"negative cost keeps the catalog total", `{"cost":-1,"is_byok":false}`, 1, false},
		{"string cost keeps the catalog total", `{"cost":"0.1","is_byok":false}`, 1, false},
		{"missing is_byok keeps the catalog total", `{"cost":0.1}`, 1, false},
		{"BYOK without details keeps the catalog total", `{"cost":0.1,"is_byok":true,"cost_details":null}`, 1, false},
		{"BYOK with an absent upstream total keeps the catalog total", `{"cost":0.1,"is_byok":true,"cost_details":{"upstream_inference_prompt_cost":0.6,"upstream_inference_completions_cost":0.3}}`, 1, false},
		{"BYOK with invalid components keeps the catalog total", `{"cost":0.1,"is_byok":true,"cost_details":{"upstream_inference_cost":null,"upstream_inference_prompt_cost":-1,"upstream_inference_completions_cost":0.3}}`, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			usage := openRouterUsage()
			usage.Cost.TotalFromProvider = new(false)
			applyOpenRouterReportedCost(usage, decodeOpenRouterAccounting(t, tc.accounting))
			if math.Abs(usage.Cost.Total-tc.want) > 1e-9 {
				t.Fatalf("total = %v, want %v", usage.Cost.Total, tc.want)
			}
			if usage.Cost.TotalFromProvider == nil || *usage.Cost.TotalFromProvider != tc.fromProvider {
				t.Fatalf("totalFromProvider = %v, want %v", usage.Cost.TotalFromProvider, tc.fromProvider)
			}
			if usage.Cost.Input != 0.25 || usage.Cost.Output != 0.75 {
				t.Fatalf("catalog components changed: %+v", usage.Cost)
			}
		})
	}
}

func openRouterFetch(body string) *http.Client {
	return &http.Client{Transport: responsesTestRoundTripperFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
}

// fromProvider reports usage.cost.totalFromProvider as Pi reads it: absent means false.
func fromProvider(cost UsageCost) bool {
	return cost.TotalFromProvider != nil && *cost.TotalFromProvider
}
