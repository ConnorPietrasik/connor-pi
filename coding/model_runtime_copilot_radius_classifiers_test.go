package coding

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

// H2: Coding-level test proving Radius classifier models refreshed from a Radius gateway
// are listed via ModelRuntime.GetModelsOfType / GetAvailableOfType and callable through ModelRuntime.Classify.
func TestModelRuntimeRadiusClassifierListingAndClassify(t *testing.T) {
	var decisionCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/config":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"baseUrl": "http://" + r.Host + "/v1",
				"models": []map[string]any{
					{
						"id": "radius-chat-1", "name": "Radius Chat 1", "reasoning": false,
						"input": []string{"text"}, "cost": map[string]any{"input": 1, "output": 2, "cacheRead": 0, "cacheWrite": 0},
						"contextWindow": 128000, "maxTokens": 4096,
					},
				},
				"decision": []map[string]any{
					{
						"id": "radius-decider-1", "name": "Radius Decider 1",
						"input": []string{"text"}, "cost": map[string]any{"input": 0.05, "output": 0, "cacheRead": 0, "cacheWrite": 0},
						"contextWindow": 32768,
					},
				},
			})
		case "/v1/decision":
			decisionCalls++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"responseId":"rad-dec-1","answers":{"approved":{"type":"bool","probability":0.88}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	modelsJSON := `{"providers":{"radius-gw":{"baseUrl":"` + srv.URL + `","oauth":"radius"}}}`
	services, _ := nativeCompatServices(t, modelsJSON, map[string]ai.Credential{
		"radius-gw": {Type: ai.CredentialAPIKey, Key: "rad-key"},
	})
	runtime := services.ModelRuntime()
	if res := runtime.Refresh(t.Context(), ai.ModelsRefreshOptions{
		Providers:    []string{"radius-gw"},
		AllowNetwork: new(true),
	}); len(res.Errors) > 0 {
		t.Fatalf("Refresh errors: %v", res.Errors)
	}

	cls, _ := runtime.GetModelOfType(ai.ModelTypeClassifier, "radius-gw", "radius-decider-1").(*ai.ClassifierModel)
	if cls == nil || cls.API != ai.ClassifierAPIPiDecision {
		t.Fatalf("expected Radius classifier model listed in coding runtime, got %#v (all=%v)", cls, runtime.GetAllModels("radius-gw"))
	}
	avail, err := runtime.GetAvailableOfType(t.Context(), ai.ModelTypeClassifier, "radius-gw")
	if err != nil || len(avail) != 1 || avail[0].ModelID() != "radius-decider-1" {
		t.Fatalf("GetAvailableOfType = %v, err=%v", avail, err)
	}
	res := runtime.Classify(t.Context(), cls, classifiersTestContext)
	if res.StopReason != ai.ClassifierStopReasonStop || decisionCalls != 1 || res.ResponseID != "rad-dec-1" {
		t.Fatalf("Classify = %+v, calls=%d", res, decisionCalls)
	}
	if len(res.Answers) != 1 || res.Answers[0].Answer != (ai.ClassifierBoolAnswer{Probability: 0.88}) {
		t.Fatalf("unexpected answers: %+v", res.Answers)
	}
}

// N1: Verify Radius typed provider keeps OAuth Login wired and reaches the Radius OAuth flow.
func TestModelRuntimeRadiusOAuthLoginPresent(t *testing.T) {
	services, _ := nativeCompatServices(t, "", nil)
	runtime := services.ModelRuntime()
	provider := runtime.GetProvider("radius")
	if provider == nil {
		t.Fatal("radius provider is nil")
	}
	if provider.Auth.OAuth == nil || provider.Auth.OAuth.Login == nil {
		t.Fatalf("radius Auth.OAuth.Login is nil (OAuth=%+v)", provider.Auth.OAuth)
	}
	// Invoking Login with an immediately canceled context proves it enters the Radius OAuth flow
	// rather than failing with "does not support oauth login".
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := provider.Auth.OAuth.Login(ctx, ai.AuthInteraction{}, ai.LoginOptions{})
	if err == nil {
		t.Fatal("expected canceled error from Radius OAuth login")
	}
	if strings.Contains(err.Error(), "does not support") {
		t.Fatalf("unexpected unsupported error: %v", err)
	}
}
