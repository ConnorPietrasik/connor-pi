package coding

import (
	"testing"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/coding/extension/host/inproc"
	icodingagent "github.com/Pi-in-Go/PiG/internal/codingagent"
)

// Pi: packages/coding-agent/src/core/settings-manager.ts:19 (CompactionModelOverride.reserveTokens); packages/coding-agent/src/core/settings-manager.ts:19 (CompactionSettingsJSON.reserveTokens); packages/coding-agent/src/core/settings-manager.ts:20 (CompactionModelOverride.keepRecentTokens); packages/coding-agent/src/core/settings-manager.ts:32 (CompactionSettingsJSON.modelOverrides); packages/coding-agent/src/core/settings-manager.ts:955 (SettingsManager.getCompactionReserveTokens).
func TestCompactionNewModelPolicyUpstream(t *testing.T) {
	// .upstream/v0.87.1/packages/coding-agent/test/suite/agent-session-compaction-model-overrides.test.ts:136
	t.Run("uses the newly selected model without changing ordinary settings", func(t *testing.T) {
		services := newTestServices(t)
		if err := services.SettingsManager().UpdateGlobal(func(settings *icodingagent.Settings) {
			settings.Compaction = &icodingagent.CompactionSettingsJSON{ReserveTokens: new(10.), ModelOverrides: map[string]icodingagent.CompactionModelOverride{"faux/big": {ReserveTokens: new(8000.), KeepRecentTokens: new(150.)}}}
		}); err != nil {
			t.Fatal(err)
		}
		smallProvider := ai.NewFauxProvider(ai.FauxConfig{ProviderID: "faux", Model: "small"})
		bigProvider := ai.NewFauxProvider(ai.FauxConfig{ProviderID: "faux", Model: "big"})
		small := &ai.Model{ID: "small", Provider: smallProvider, Capabilities: ai.ModelCapabilities{ContextWindow: 4000, MaxOutputTokens: 3000}}
		big := &ai.Model{ID: "big", Provider: bigProvider, Capabilities: ai.ModelCapabilities{ContextWindow: 10000, MaxOutputTokens: 3000}}
		session, err := NewSession(services, SessionOptions{Model: small, SkipBuiltinTools: true})
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := session.Close(); err != nil {
				t.Error(err)
			}
		}()
		session.ReplaceRunner(inproc.NewRunner([]extension.Extension{{Handlers: map[string][]extension.HandlerFn{"session_before_compact": {func(args ...any) (any, error) {
			prep := args[0].(extension.SessionBeforeCompactEvent).Preparation
			return extension.SessionBeforeCompactResult{Compaction: &extension.CompactionResult{Summary: "big model summary", FirstKeptEntryID: prep.FirstKeptEntryID, TokensBefore: prep.TokensBefore}}, nil
		}}}}}, t.TempDir()))
		seedCompactionCatalogHistory(t, session, 2500)
		smallProvider.SetResponses([]ai.FauxResponseStep{ai.FauxStaticStep(ai.FauxResponse{Content: []ai.FauxContentBlock{ai.FauxText("small response")}, StopReason: "stop"})})
		events := runCompactionCatalogOperation(t, session, func() error { _, err := session.Send(t.Context(), "continue on small"); return err })
		for _, event := range events {
			if _, ok := event.(agent.CompactionStartEvent); ok {
				t.Fatal("small model compacted")
			}
		}
		seedCompactionCatalogHistory(t, session, 2500)
		bigProvider.SetResponses([]ai.FauxResponseStep{ai.FauxStaticStep(ai.FauxResponse{Content: []ai.FauxContentBlock{ai.FauxText("big response")}, StopReason: "stop"})})
		events = runCompactionCatalogOperation(t, session, func() error {
			if err := session.SetModel(big); err != nil {
				return err
			}
			_, err := session.Send(t.Context(), "continue on big")
			return err
		})
		var ends []agent.CompactionEndEvent
		for _, event := range events {
			if end, ok := event.(agent.CompactionEndEvent); ok {
				ends = append(ends, end)
			}
		}
		if len(ends) != 1 || ends[0].Summary != "big model summary" {
			t.Fatalf("ends=%+v", ends)
		}
		if got, err := services.SettingsManager().GetCompactionReserveTokens(); got != 10 || err != nil {
			t.Fatalf("ordinary reserve=%d", got)
		}
		if err := session.SetModel(small); err != nil {
			t.Fatal(err)
		}
		settings, err := session.compactionSettings()
		if err != nil {
			t.Fatal(err)
		}
		if got := settings.ReserveTokens; got != 10 {
			t.Fatalf("small reserve=%d", got)
		}
	})
}
