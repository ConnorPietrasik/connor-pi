// SPDX-License-Identifier: MIT

package ai

import (
	"context"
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

func recordingFetch(seen *string) *http.Client {
	return &http.Client{Transport: FetchFunction(func(request *http.Request) (*http.Response, error) {
		*seen = request.URL.String()
		return &http.Response{StatusCode: 400, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}")), Request: request}, nil
	})}
}
