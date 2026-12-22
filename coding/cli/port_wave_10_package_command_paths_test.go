package cli

// pi: packages/coding-agent/src/package-manager-cli.ts

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding"
)

// Constructor ownership supporting package-command-paths.test.ts:460 and model-runtime.ts:173-226.
func TestPortWave10ModelRuntimeCreation(t *testing.T) {
	t.Run("explicit model path is loaded and retained across refresh", func(t *testing.T) {
		f := newPackageCommandPathsFixture(t)
		path := filepath.Join(f.root, "configuration", "custom.json")
		authPath := filepath.Join(f.root, "credentials", "selected.json")
		writeStartupFixtureFile(t, authPath, `{"custom":{"type":"api_key","key":"selected-key"}}`)
		writeStartupFixtureFile(t, path, `{"providers":{"custom":{"api":"openai-completions","baseUrl":"https://custom.invalid","models":[{"id":"first"}]}}}`)
		writeStartupFixtureFile(t, filepath.Join(f.agentDir, "models.json"), `{"providers":{"wrong":{"api":"openai-completions","baseUrl":"https://wrong.invalid","models":[{"id":"wrong"}]}}}`)
		runtime, err := coding.CreateModelRuntime(t.Context(), coding.CreateModelRuntimeOptions{AuthPath: authPath, ModelsPath: new(&path)})
		require.NoError(t, err)
		require.NotNil(t, runtime.GetModel("custom", "first"))
		assert.Nil(t, runtime.GetModel("wrong", "wrong"))
		check, err := runtime.CheckAuth(t.Context(), "custom")
		require.NoError(t, err)
		require.NotNil(t, check)
		assert.Equal(t, ai.CredentialAPIKey, check.Type)
		writeStartupFixtureFile(t, path, `{"providers":{"custom":{"api":"openai-completions","baseUrl":"https://custom.invalid","models":[{"id":"second"}]}}}`)
		result := runtime.Refresh(t.Context(), ai.ModelsRefreshOptions{AllowNetwork: new(false)})
		assert.False(t, result.Aborted)
		assert.Empty(t, result.Errors)
		assert.Nil(t, runtime.GetModel("custom", "first"))
		assert.NotNil(t, runtime.GetModel("custom", "second"))
	})

	t.Run("null model path disables the default file and refreshOnCreate false does not read the store", func(t *testing.T) {
		f := newPackageCommandPathsFixture(t)
		writeStartupFixtureFile(t, filepath.Join(f.agentDir, "models.json"), `{"providers":{"wrong":{"api":"openai-completions","baseUrl":"https://wrong.invalid","models":[{"id":"wrong"}]}}}`)
		var reads atomic.Int32
		store := initialCatalogStore{InMemoryModelsStore: ai.NewInMemoryModelsStore(), read: func(context.Context, string) (*ai.ModelsStoreEntry, error) {
			reads.Add(1)
			return nil, nil
		}}
		runtime, err := coding.CreateModelRuntime(t.Context(), coding.CreateModelRuntimeOptions{ModelsPath: new((*string)(nil)), ModelsStore: store, RefreshOnCreate: new(false)})
		require.NoError(t, err)
		assert.Nil(t, runtime.GetModel("wrong", "wrong"))
		assert.Zero(t, reads.Load())
	})

}
