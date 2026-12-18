package ai

// Ports packages/ai/src/providers/all.ts (built-in model accessors and provider assembly), providers/typesafe.ts
// and the classifier registrations of providers/{opencode,openrouter,vercel-ai-gateway}.ts.
//
// Ports packages/ai/src/providers/github-copilot.ts (its classifier registration: builtinClassifiers, the typesafe-system-one entry).

import (
	"slices"
)

// This fork registers no built-in provider: GeneratedProviders is empty, so BuiltinProviders and BuiltinModels return
// nothing and every model comes from the agent directory's models.json, an extension, or a models store. What stays here
// is the catalog accessors above and the two provider-keyed policy tables below, which serve providers that register
// themselves rather than catalog providers: internal/codingagent builds a ModelsProvider for a native or extension
// provider and asks these tables for its model filter and its classifier implementations.

// GetBuiltinClassifierModels lists the built-in classifier models of one provider, in catalog order. The models are
// copies: changing one does not change the catalog.
func GetBuiltinClassifierModels(provider string) []*ClassifierModel {
	var models []*ClassifierModel
	for i := range GeneratedClassifierModels {
		if GeneratedClassifierModels[i].Provider == provider {
			models = append(models, cloneClassifierModel(&GeneratedClassifierModels[i]))
		}
	}
	return models
}

// GetBuiltinClassifierModel reads one built-in classifier model, or nil.
func GetBuiltinClassifierModel(provider, id string) *ClassifierModel {
	for i := range GeneratedClassifierModels {
		if model := &GeneratedClassifierModels[i]; model.Provider == provider && model.ID == id {
			return cloneClassifierModel(model)
		}
	}
	return nil
}

func cloneClassifierModel(model *ClassifierModel) *ClassifierModel {
	clone := *model
	clone.Headers = cloneStringMap(model.Headers)
	clone.Input = slices.Clone(model.Input)
	return &clone
}

// GetBuiltinModels lists the built-in chat models of one provider.
func GetBuiltinModels(provider string) []*Model {
	if provider == "" {
		return nil
	}
	var models []*Model
	for _, generated := range ListModels(provider) {
		models = append(models, generated.ToModel())
	}
	return models
}

// GetAllBuiltinModels lists the built-in chat, image and classifier models of one provider.
func GetAllBuiltinModels(provider string) []AnyModel {
	var models []AnyModel
	for _, model := range GetBuiltinModels(provider) {
		models = append(models, model)
	}
	for _, image := range GetImageModels(BuiltinImageProvider(provider)) {
		models = append(models, &image)
	}
	for _, classifier := range GetBuiltinClassifierModels(provider) {
		models = append(models, classifier)
	}
	return models
}

// builtinClassifiers are the classifier implementations of the providers that serve classifier models.
func builtinClassifiers(provider string) ProviderClassifierMap {
	switch provider {
	case "typesafe", "opencode", "opencode-go", "baseten", "openrouter", "vercel-ai-gateway": //portlint:allow providerliteral upstream packages/ai/src/providers/all.ts registers built-in classifier providers
		return ProviderClassifierMap{ClassifierAPITypesafeSystemOne: TypesafeSystemOneAPI()}
	case "github-copilot": //portlint:allow providerliteral the built-in registry entry for providers/github-copilot.ts:70 `classifiers: { "openai-decisions": copilotV1(...), "typesafe-system-one": copilotV1(...) }`
		return ProviderClassifierMap{
			ClassifierAPIOpenAIDecisions:   githubCopilotV1(OpenAIDecisionsAPI()),
			ClassifierAPITypesafeSystemOne: githubCopilotV1(TypesafeSystemOneAPI()),
		}
	case "openai": //portlint:allow providerliteral the built-in registry entry for providers/openai.ts:31 `classifiers: { "openai-decisions": ... }`
		return ProviderClassifierMap{ClassifierAPIOpenAIDecisions: OpenAIDecisionsAPI()}
	}
	return nil
}

// builtinFilterAllModels are the availability policies of the providers that hide models for some credentials
// (providers/openai.ts filterAllModels).
var builtinFilterAllModels = map[string]func([]AnyModel, *Credential) []AnyModel{
	"github-copilot": filterGitHubCopilotAllModels,
	// Sign in with ChatGPT tokens only reach the Responses API; the Decisions API rejects them.
	"openai": func(models []AnyModel, credential *Credential) []AnyModel {
		if credential == nil || credential.Type != CredentialOAuth {
			return models
		}
		return slices.DeleteFunc(slices.Clone(models), func(model AnyModel) bool { return IsModelType(model, ModelTypeClassifier) })
	},
}

// builtinStreamWrappers are the providers whose upstream constructor wraps their API streams (providers/opencode.ts, opencode-go.ts: withOpenCodeSessionHeader). WrapBuiltinProvider applies the same table to a per-model provider.
var builtinStreamWrappers = map[string]func(*ProviderStreams) *ProviderStreams{
	"opencode":    WithOpenCodeSessionHeader,
	"opencode-go": WithOpenCodeSessionHeader,
}

// BuiltinProviders returns every built-in provider, freshly constructed. This fork's catalog lists no provider, so
// there is none to construct: every model comes from the agent directory's models.json, an extension, or a models store.
func BuiltinProviders() []*ModelsProvider { return nil }

// BuiltinModels returns a Models collection with every built-in provider registered.
func BuiltinModels(options ...CreateModelsOptions) *Models {
	models := CreateModels(options...)
	for _, provider := range BuiltinProviders() {
		models.SetProvider(provider)
	}
	return models
}
