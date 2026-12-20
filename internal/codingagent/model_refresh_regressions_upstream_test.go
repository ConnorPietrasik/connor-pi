package codingagent

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/Pi-in-Go/PiG/ai"
)

func TestModelsJSONHotReloadUpstream6999(t *testing.T) {
	// .upstream/v0.87.1/packages/coding-agent/test/suite/regressions/6999-models-json-hot-reload.test.ts:59
	t.Run("reloads models.json when opening /model", func(t *testing.T) {
		clearAllAuthEnv(t)
		t.Setenv("PI_OFFLINE", "1")
		dir := t.TempDir()
		write := func(provider, model string) {
			t.Helper()
			data := fmt.Sprintf(`{"providers":{%q:{"baseUrl":"https://example.test/v1","api":"openai-completions","apiKey":"test-key","models":[{"id":%q}]}}}`, provider, model)
			if err := os.WriteFile(filepath.Join(dir, "models.json"), []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		write("old-provider", "old-model")
		registry := NewModelRegistry(dir)
		registry.SetModelsStore(ai.NewInMemoryModelsStore())
		if _, ok := registry.Resolve("old-provider", "old-model"); !ok {
			t.Fatal("initial model missing")
		}
		write("new-provider", "new-model")
		synctest.Test(t, func(t *testing.T) {
			m, _ := newExtensionDialogProbeSized(t, 120, 40)
			m.opts.AgentDir = dir
			m.opts.ModelRegistry = registry
			m.runCtx = t.Context()
			m.statusLine = NewFooterComponent(nil, "", nil)
			done := make(chan struct{})
			go func() { m.pickModel(t.Context(), ""); close(done) }()
			synctest.Wait()
			rendered := strings.Join(m.editorContainer.Render(120), "\n")
			if !strings.Contains(rendered, "new-model") || !strings.Contains(rendered, "[new-provider]") || strings.Contains(rendered, "old-model") {
				t.Errorf("selector = %q", rendered)
			}
			input, _ := m.modalRoute()
			input <- []byte("\x1b")
			<-done
		})
	})
}
