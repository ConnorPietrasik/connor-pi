package requestvalidity

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func rules(violations []Violation) string {
	names := make([]string, len(violations))
	for i, v := range violations {
		names[i] = v.Rule
	}
	return strings.Join(names, ",")
}

// Each case is a request body written from the provider's documented contract, not captured from PiG output.
func TestCheckBodyContracts(t *testing.T) {
	cases := []struct {
		name string
		api  string
		body string
		want string
	}{

		{"chat valid", "openai-completions", `{"messages":[{"role":"system","content":"s"},{"role":"user","content":"hi"},{"role":"assistant","tool_calls":[{"id":"a"},{"id":"b"}]},{"role":"tool","tool_call_id":"a"},{"role":"tool","tool_call_id":"b"},{"role":"user","content":"next"}]}`, ""},
		{"chat system between", "openai-completions", `{"messages":[{"role":"user","content":"hi"},{"role":"assistant","tool_calls":[{"id":"a"}]},{"role":"system","content":"update"},{"role":"tool","tool_call_id":"a"}]}`, "between-call-and-result,result-has-call"},
		{"chat missing result", "openai-completions", `{"messages":[{"role":"user","content":"hi"},{"role":"assistant","tool_calls":[{"id":"a"},{"id":"b"}]},{"role":"tool","tool_call_id":"a"},{"role":"user","content":"next"}]}`, "between-call-and-result"},
		{"chat orphan tool", "openai-completions", `{"messages":[{"role":"user","content":"hi"},{"role":"tool","tool_call_id":"a"}]}`, "result-has-call"},
		{"chat duplicate result", "openai-completions", `{"messages":[{"role":"user","content":"hi"},{"role":"assistant","tool_calls":[{"id":"a"}]},{"role":"tool","tool_call_id":"a"},{"role":"tool","tool_call_id":"a"}]}`, "duplicate-result"},


		{"responses valid", "openai-responses", `{"input":[{"role":"user","content":"hi"},{"type":"reasoning"},{"type":"function_call","call_id":"a"},{"type":"function_call","call_id":"b"},{"type":"function_call_output","call_id":"a"},{"type":"function_call_output","call_id":"b"},{"role":"user","content":"next"}]}`, ""},
		// One assistant message whose text and reasoning follow its call: Pi emits the items in block order and the API documents no error for it.
		{"responses text after call", "openai-responses", `{"input":[{"role":"user","content":"hi"},{"type":"function_call","call_id":"a"},{"type":"message","role":"assistant","content":[]},{"type":"reasoning"},{"type":"function_call","call_id":"b"},{"type":"function_call_output","call_id":"a"},{"type":"function_call_output","call_id":"b"}]}`, ""},
		{"responses user between", "openai-responses", `{"input":[{"role":"user","content":"hi"},{"type":"function_call","call_id":"a"},{"role":"user","content":"x"},{"type":"function_call_output","call_id":"a"}]}`, "between-call-and-result,result-has-call"},
		{"responses missing output", "openai-responses", `{"input":[{"role":"user","content":"hi"},{"type":"function_call","call_id":"a"}]}`, "call-has-result"},
		{"responses orphan output", "openai-responses", `{"input":[{"role":"user","content":"hi"},{"type":"function_call_output","call_id":"a"}]}`, "result-has-call"},

		{"google valid", "google-generative-ai", `{"contents":[{"role":"user","parts":[{"text":"hi"}]},{"role":"model","parts":[{"functionCall":{"name":"f"}},{"functionCall":{"name":"g"}}]},{"role":"user","parts":[{"functionResponse":{"name":"f"}},{"functionResponse":{"name":"g"}}]}]}`, ""},
		{"google call after model", "google-generative-ai", `{"contents":[{"role":"user","parts":[{"text":"hi"}]},{"role":"model","parts":[{"text":"x"}]},{"role":"model","parts":[{"functionCall":{"name":"f"}}]},{"role":"user","parts":[{"functionResponse":{"name":"f"}}]}]}`, "call-turn-order"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := rules(CheckBody(tc.api, []byte(tc.body))); got != tc.want {
				t.Fatalf("violations = %q, want %q: %v", got, tc.want, CheckBody(tc.api, []byte(tc.body)))
			}
		})
	}
}

func TestEnforceIsOnInTests(t *testing.T) {
	if !Enabled() {
		t.Fatal("the checker must be on in a test binary")
	}
	// Enforce with a violation and no collector ends the process; TestFailEndsTheProcess runs it in a child.
	Enforce(Allow(context.Background()), "openai-completions", []Violation{{Rule: "result-has-call", Detail: "x"}})
	Enforce(context.Background(), "openai-completions", nil)
}

// An agent loop recovers a provider's panic into an error turn; the violation must still stop the process.
func TestFailEndsTheProcessEvenInsideARecover(t *testing.T) {
	if os.Getenv("REQUESTVALIDITY_CHILD") == "1" {
		func() {
			defer func() { _ = recover() }()
			Enforce(context.Background(), "openai-completions", []Violation{{Rule: "result-has-call", Detail: "orphan"}})
		}()
		os.Exit(0)
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestFailEndsTheProcessEvenInsideARecover$")
	cmd.Env = append(os.Environ(), "REQUESTVALIDITY_CHILD=1", "PIG_REQUEST_VALIDITY_REPORT=")
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "requestvalidity: invalid openai-completions request") || !strings.Contains(string(out), "result-has-call: orphan") {
		t.Fatalf("the child survived or did not name the violation: err=%v\n%s", err, out)
	}
}

func TestEnforceReport(t *testing.T) {
	path := t.TempDir() + "/report.tsv"
	t.Setenv("PIG_REQUEST_VALIDITY_REPORT", path)
	Enforce(context.Background(), "openai-completions", []Violation{{Rule: "call-has-result", Detail: "line1\nline2"}})
	data, err := os.ReadFile(path)
	if err != nil || !strings.HasPrefix(string(data), "openai-completions\tcall-has-result\tline1 line2\t") {
		t.Fatalf("report = %q, %v", data, err)
	}
}

func TestCollectRecordsInsteadOfPanicking(t *testing.T) {
	ctx, collector := Collect(context.Background())
	Enforce(ctx, "openai-completions", []Violation{{Rule: "call-has-result", Detail: "a"}})
	got := collector.Violations()
	if len(got) != 1 || got[0] != "openai-completions call-has-result: a" {
		t.Fatalf("violations = %q", got)
	}
}

func TestCollectAllRecordsRequestsWhoseContextCarriesNoCollector(t *testing.T) {
	collector := CollectAll(t)
	Enforce(context.Background(), "openai-completions", []Violation{{Rule: "duplicate-result", Detail: "b"}})
	got := collector.Violations()
	if len(got) != 1 || got[0] != "openai-completions duplicate-result: b" {
		t.Fatalf("violations = %q", got)
	}
}
