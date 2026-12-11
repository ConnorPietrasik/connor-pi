// SPDX-License-Identifier: MIT

package ai

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Pi-in-Go/PiG/ai"
	"io"
	"net/http"
	"strings"
	"testing"
)

type azureURLOracleRow struct {
	Name         string `json:"name"`
	Resolve      bool   `json:"resolve"`
	ResourceName string `json:"resourceName,omitempty"`
	EnvBaseURL   string `json:"envBaseURL,omitempty"`
	ModelBaseURL string `json:"modelBaseURL,omitempty"`
	BaseURL      string `json:"baseURL,omitempty"`
	APIVersion   string `json:"apiVersion,omitempty"`
}

type llamaOracleQuestion struct {
	ID           string              `json:"id"`
	Type         string              `json:"type"`
	Instructions string              `json:"instructions"`
	Criteria     []llamaOracleChoice `json:"criteria"`
	Levels       []string            `json:"levels"`
	Yes          string              `json:"yes,omitempty"`
	No           string              `json:"no,omitempty"`
}

type providerDroppedCase struct {
	name   string
	pi     [4]string
	d120   bool
	bodies func() [][][]byte
	make   func(baseURL string) Provider
}

type providerErrorCase struct {
	name string
	pi   [4]string
	make func(baseURL string) Provider
}

func azureGoRequestURL(t *testing.T, row azureURLOracleRow) (string, string) {
	t.Helper()
	// Clear every Azure endpoint env var explicitly so the developer's shell cannot leak a real endpoint.
	t.Setenv("AZURE_OPENAI_BASE_URL", row.EnvBaseURL)
	t.Setenv("AZURE_OPENAI_RESOURCE_NAME", row.ResourceName)
	t.Setenv("AZURE_OPENAI_API_VERSION", row.APIVersion)
	t.Setenv("AZURE_OPENAI_DEPLOYMENT_NAME_MAP", "")
	t.Setenv("AZURE_OPENAI_API_KEY", "")

	user := NormalizeContext(Context{Messages: []Message{UserMessage{Content: UserContentBlocks{TextContent{Text: "hi"}}}}})
	var seen string
	provider := NewAzureOpenAIResponsesProvider(AzureOpenAIResponsesConfig{
		APIKey:     "k",
		Model:      "m",
		ProviderID: "azure-openai-responses",
		BaseURL:    row.ModelBaseURL,
	})
	stream, err := provider.Stream(t.Context(), user, StreamOptions{Fetch: recordingFetch(&seen)})
	msg := streamErrorText(stream, err)
	return seen, msg
}

func canceledContext() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func expiryModels(t *testing.T, stored Credential, provider *ModelsProvider) *Models {
	t.Helper()
	store := NewInMemoryCredentialStore()
	if _, err := store.Modify(context.Background(), "p", func(*Credential) (*Credential, error) { return &stored, nil }); err != nil {
		t.Fatal(err)
	}
	models := CreateModels(CreateModelsOptions{Credentials: store})
	models.SetProvider(provider)
	return models
}

type llamaOracleChoice struct {
	Key         string `json:"key"`
	Description string `json:"description"`
}

func radiusModelIDs(models []*Model) []string {
	ids := make([]string, len(models))
	for i, model := range models {
		ids[i] = model.ID
	}
	return ids
}

func withNowMillis(t *testing.T, now int64) {
	t.Helper()
	previous := nowMillis
	nowMillis = func() int64 { return now }
	t.Cleanup(func() { nowMillis = previous })
}

func recordingFetch(seen *string) *http.Client {
	return &http.Client{Transport: FetchFunction(func(request *http.Request) (*http.Response, error) {
		*seen = request.URL.String()
		return &http.Response{StatusCode: 400, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}")), Request: request}, nil
	})}
}

func streamErrorText(stream *AssistantMessageEventStream, err error) string {
	if err != nil {
		return err.Error()
	}
	for range stream.Events(context.Background()) {
	}
	return stream.Result().ErrorMessage
}

func captureImageToolPayload(t *testing.T, provider ai.Provider, request ai.Context) string {
	t.Helper()
	captured := ""
	sentinel := errors.New("payload captured")
	stream, err := provider.Stream(t.Context(), ai.NormalizeContext(request), ai.StreamOptions{Env: ai.ProviderEnv{"AWS_BEDROCK_SKIP_AUTH": "1", "AWS_REGION": "us-east-1"}, Transport: ai.TransportSSE, OnPayload: func(payload any, _ *ai.Model) (any, error) {
		raw, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		captured = string(raw)
		return nil, sentinel
	}})
	if err == nil && stream != nil {
		_ = stream.Result()
	} else if !errors.Is(err, sentinel) {
		t.Fatalf("payload capture failed: %v", err)
	}
	if captured == "" {
		t.Fatal("provider did not construct payload")
	}
	return captured
}
