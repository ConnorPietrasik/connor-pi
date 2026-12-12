package providers

import (
	"testing"

	. "github.com/Pi-in-Go/PiG/internal/modelgen"
)

func claudeModelsDevEntry(id string, reasoning *Obj, canonicalID string) *Obj {
	entry := O(
		"id", id,
		"type", "chat",
		"name", id,
		"modalities", O("input", Strings("text"), "output", Strings("text")),
		"capabilities", O("tools", O("supported", true), "reasoning", reasoning),
		"api", O(),
	)
	if canonicalID != "" {
		entry.Set("canonical_id", canonicalID)
	}
	return entry
}

// Verifies Groq SkipDeprecated (8c47efc7b), Mistral mistral-medium-3.5 removal (8c47efc7b),
// OpenAI gpt-5-chat-latest removal (b3adbc804), and Copilot gpt-6-luna-decisions + OpenAIDecisionsCost (90ef46ffe).
func TestV161CatalogRemovalsAndDecisions(t *testing.T) {
	t.Run("Groq skips deprecated models", func(t *testing.T) {
		sources := &CatalogSources{
			ModelsDev: O("groq", O("models", O(
				"llama-3.3-70b-versatile", O("id", "llama-3.3-70b-versatile", "type", "chat", "name", "Old", "status", "deprecated", "modalities", O("input", Strings("text"), "output", Strings("text")), "capabilities", O("tools", O("supported", true)), "api", O()),
				"openai/gpt-oss-120b", O("id", "openai/gpt-oss-120b", "type", "chat", "name", "Active", "modalities", O("input", Strings("text"), "output", Strings("text")), "capabilities", O("tools", O("supported", true)), "api", O()),
			))),
		}
		catalog, err := provBBuild(t, "groq", sources, false)
		if err != nil {
			t.Fatal(err)
		}
		models := provBModelsOf(catalog)
		if models["llama-3.3-70b-versatile"] != nil {
			t.Fatalf("expected deprecated Groq model skipped, got %v", models["llama-3.3-70b-versatile"])
		}
		if models["openai/gpt-oss-120b"] == nil {
			t.Fatal("expected active Groq model kept")
		}
	})

	t.Run("Mistral drops hand-added mistral-medium-3.5 and OpenAI drops gpt-5-chat-latest", func(t *testing.T) {
		sources := &CatalogSources{ModelsDev: O("mistral", O("models", O()), "openai", O("models", O()))}
		mistralCat, err := provBBuild(t, "mistral", sources, false)
		if err != nil {
			t.Fatal(err)
		}
		if provBModelsOf(mistralCat)["mistral-medium-3.5"] != nil {
			t.Fatal("expected mistral-medium-3.5 removed from Mistral catalog")
		}
		openaiCat, err := provBBuild(t, "openai", sources, false)
		if err != nil {
			t.Fatal(err)
		}
		if provBModelsOf(openaiCat)["gpt-5-chat-latest"] != nil {
			t.Fatal("expected gpt-5-chat-latest removed from OpenAI catalog")
		}
	})

	t.Run("Copilot lists gpt-6-luna-decisions with shared OpenAIDecisionsCost", func(t *testing.T) {
		sources := &CatalogSources{ModelsDev: O("github-copilot", O("models", O()), "openai", O("models", O()))}
		copilotCat, err := provBBuild(t, "github-copilot", sources, false)
		if err != nil {
			t.Fatal(err)
		}
		var found *Obj
		for _, c := range copilotCat.Classifier {
			if c.Str("id") == "gpt-6-luna-decisions" {
				found = c
				break
			}
		}
		if found == nil {
			t.Fatalf("expected gpt-6-luna-decisions in Copilot classifiers, got %v", copilotCat.Classifier)
		}
		if found.Str("api") != "openai-decisions" || found.Num("contextWindow") != 872000 {
			t.Fatalf("unexpected gpt-6-luna-decisions metadata: %v", found)
		}
		cost := found.Object("cost")
		want := OpenAIDecisionsCost()
		if cost.Num("input") != want.Num("input") || cost.Num("cacheRead") != 0.1 || cost.Num("cacheWrite") != 0.1 {
			t.Fatalf("cost=%v want=%v", cost, want)
		}
	})
}
