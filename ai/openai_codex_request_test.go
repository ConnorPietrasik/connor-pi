package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func codexTestToken(t *testing.T, accountID string) string {
	t.Helper()
	return codexTestTokenForAccount(accountID)
}

func codexTestTokenForAccount(accountID string) string {
	claims, _ := json.Marshal(map[string]any{
		codexJWTClaimPath: map[string]string{"chatgpt_account_id": accountID},
	})
	return "header." + base64.RawURLEncoding.EncodeToString(claims) + ".signature"
}

func TestOpenAICodexResponses_ReasoningOffUsesModelOffMapping(t *testing.T) {
	var payload map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"type\":\"response.done\",\"response\":{\"id\":\"response-off\",\"status\":\"completed\"}}\n\n"))
	}))
	defer server.Close()
	provider := NewOpenAICodexResponsesProvider(OpenAICodexResponsesConfig{
		APIKey: codexTestToken(t, "acct_off"), Model: "gpt-5-mini", ProviderID: "openai-codex", BaseURL: server.URL,
	})
	stream, err := provider.Stream(context.Background(), NormalizeContext(Context{Messages: []Message{UserMessage{Content: UserText("hi")}}}), StreamOptions{
		Transport: TransportSSE,
		Thinking:  "",
		OnPayload: func(value any, _ *Model) (any, error) {
			encoded, marshalErr := json.Marshal(value)
			if marshalErr == nil {
				marshalErr = json.Unmarshal(encoded, &payload)
			}
			return nil, marshalErr
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result := stream.Result(); result.StopReason != StopReasonStop {
		t.Fatalf("stop=%q error=%q", result.StopReason, result.ErrorMessage)
	}
	if got := payload["reasoning"]; got != nil {
		t.Errorf("reasoning = %#v, want omitted because this model maps off to null", got)
	}
	if got := payload["include"]; !jsonObjectsEqual(got, []any{"reasoning.encrypted_content"}) {
		t.Errorf("include = %#v, want encrypted reasoning", got)
	}
}

func TestConvertResponsesMessages_EmptyV1TextSignatureUsesFallbackID(t *testing.T) {
	provider := &openAIResponsesProvider{cfg: OpenAIResponsesConfig{Model: "gpt-5-mini", ProviderID: "openai-codex", Codex: true}}
	items, err := provider.convertMessages([]Message{AssistantMessage{Content: []AssistantContentBlock{
		TextContent{Text: "answer", TextSignature: `{"v":1,"id":"","phase":"commentary"}`},
	}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != "msg_pi_0" || items[0].Phase != "commentary" {
		t.Fatalf("items = %+v, want fallback id msg_pi_0 with commentary phase", items)
	}
}

func jsonObjectsEqual(got, want any) bool {
	gotJSON, _ := json.Marshal(got)
	wantJSON, _ := json.Marshal(want)
	return bytes.Equal(gotJSON, wantJSON)
}
