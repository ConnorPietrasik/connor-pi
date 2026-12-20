package ai

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The text JSON.stringify writes as it is and encoding/json escapes: '<', '>', '&', U+2028 and U+2029.
const stringifyLiteralText = "a <b> & c \u2028 d \u2029 e"

// api/openrouter-images.ts sends its request through the OpenAI SDK's chat.completions.create, which writes JSON.stringify(body).
func TestOpenRouterImagesRequestWritesCharactersAsJSONStringifyDoes(t *testing.T) {
	var body []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	model := ImageModel{ID: "m", API: APIImagesOpenRouter, Provider: "openrouter", BaseURL: server.URL, Output: []string{"image"}}
	request := ImagesContext{Input: []ImagesInputContent{TextContent{Text: stringifyLiteralText}}}
	if _, err := OpenRouterImagesAPI().GenerateImages(context.Background(), &model, request, ImagesOptions{APIKey: "sk-escape"}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(body, []byte(stringifyLiteralText)) {
		t.Fatalf("request body does not hold %q as JSON.stringify writes it:\n%s", stringifyLiteralText, body)
	}
}

// api/pi-messages.ts:400 posts body: JSON.stringify(payload).
func TestPiMessagesRequestWritesCharactersAsJSONStringifyDoes(t *testing.T) {
	provider := &piMessagesProvider{cfg: PiMessagesConfig{Model: "m", ProviderID: "p"}}
	body, err := provider.payload(NormalizeContext(Context{Messages: []Message{UserMessage{Content: UserText(stringifyLiteralText)}}}), StreamOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(body, []byte(stringifyLiteralText)) {
		t.Fatalf("request body does not hold %q as JSON.stringify writes it:\n%s", stringifyLiteralText, body)
	}
}
