// SPDX-License-Identifier: MIT

package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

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

func captureImageToolPayload(t *testing.T, provider Provider, request Context) string {
	t.Helper()
	captured := ""
	sentinel := errors.New("payload captured")
	stream, err := provider.Stream(t.Context(), NormalizeContext(request), StreamOptions{Env: ProviderEnv{"AWS_BEDROCK_SKIP_AUTH": "1", "AWS_REGION": "us-east-1"}, Transport: TransportSSE, OnPayload: func(payload any, _ *Model) (any, error) {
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
