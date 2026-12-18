package ai

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

// loneHigh is the WTF-8 spelling of String.fromCharCode(0xd83d).
const loneHigh = "\xed\xa0\xbd"

func TestMessageTextSanitizesLoneSurrogatesOnTheWire(t *testing.T) {
	// Pi sanitizes system, user and assistant text in every provider converter: anthropic-messages.ts:1089,1098,1255,1276,1284,1318; openai-completions.ts:1251,1257,1266,1297; google-shared.ts:207,212,242; google-generative-ai.ts:393. The unicode-surrogate.test.ts provider/auth matrix supplies the provider shapes.
	text := "unpaired " + loneHigh + " end"
	want := "unpaired  end"
	seen := map[string]bool{}
	for _, tc := range unicodeUpstreamCases() {
		key := tc.provider + "/" + tc.model + "/" + map[bool]string{false: "key", true: "oauth"}[tc.oauth]
		if tc.kind != 2 || seen[key] {
			continue
		}
		seen[key] = true
		model, ok := LookupModelExact(tc.provider + "/" + tc.model)
		if ok && !BuiltAPI(model.API) {
			// A build with this API's pig_strip tag sends no request for the model.
			continue
		}
		t.Run(key, func(t *testing.T) {
			if !ok {
				t.Fatal("missing upstream model")
			}
			reached := false
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				reached = true
				decoded, err := decodeMatrixRequest(r)
				if err != nil {
					t.Error(err)
				}
				for _, role := range []string{"system", "user-text", "assistant", "user-block"} {
					expected := role + ": " + want
					if !jsonContainsText(decoded, expected) {
						t.Errorf("%s text was not sanitized: %v", role, decoded)
					}
				}
				writeMatrixUsageResponse(t, w, model.API, "ok", false)
			}))
			defer server.Close()
			provider := newMatrixProvider(t, model, server.URL, tc.oauth)
			defer func() {
				if err := provider.Close(); err != nil {
					t.Error(err)
				}
			}()
			request := Context{SystemPrompt: "system: " + text, Messages: []Message{
				UserMessage{Content: UserText("user-text: " + text), Timestamp: 1},
				AssistantMessage{Content: []AssistantContentBlock{TextContent{Text: "assistant: " + text}}, API: model.API, Provider: model.Provider, Model: model.ID, StopReason: StopReasonStop, Timestamp: 2},
				UserMessage{Content: UserContentBlocks{TextContent{Text: "user-block: " + text}}, Timestamp: 3},
			}}
			options := StreamOptions{ModelCost: model.ToModel().CostRates(), Transport: TransportSSE}
			stream, err := provider.Stream(t.Context(), NormalizeContext(request), options)
			if err != nil {
				t.Fatal(err)
			}
			if response := stream.Result(); response.StopReason == StopReasonError {
				t.Fatalf("error=%s", response.ErrorMessage)
			}
			if !reached {
				t.Fatal("no request reached the server")
			}
		})
	}
}

func TestOpenAICompletionsSanitizesTextButNotReasoningFields(t *testing.T) {
	// openai-completions.ts:1260-1266 filters user parts by raw length before sanitizing; 1316-1319 sanitizes thinking sent as text, while 1338-1339 copies reasoning fields unchanged.
	messages := []Message{
		UserMessage{Content: UserContentBlocks{TextContent{Text: loneHigh}}},
		AssistantMessage{Content: []AssistantContentBlock{ThinkingContent{Thinking: "r" + loneHigh, ThinkingSignature: "reasoning_content"}, TextContent{Text: "a" + loneHigh}}},
	}
	out, err := convertMessages(messages, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || !reflect.DeepEqual(out[0].Content, []oaiContentPart{{Type: "text", Text: new("")}}) || out[1].Content != "a" || out[1].ReasoningContent == nil || *out[1].ReasoningContent != "r"+loneHigh {
		t.Fatalf("messages=%#v", out)
	}
	asText, err := convertMessagesInternal(messages[1:], false, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if want := []oaiContentPart{{Type: "text", Text: new("r")}, {Type: "text", Text: new("a")}}; len(asText) != 1 || !reflect.DeepEqual(asText[0].Content, want) {
		t.Fatalf("thinking-as-text=%#v, want %#v", asText, want)
	}
}
