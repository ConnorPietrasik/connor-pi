package configschema

// Mirrors packages/ai/src/providers/compat-schema.ts, built with pi-schema builders (second part: the merged provider schema).

// GoogleCompatSchema is compat-schema.ts GoogleCompatSchema (Pi fe8a6f5dc, #12371).
func GoogleCompatSchema() *Schema {
	return OpenObject([]Prop{
		optionalCompatBoolean("supportsStrictMode", D("Whether the model enforces strict tools through Gemini's VALIDATED function-calling mode. Default: true for model IDs containing gemini-3 or a later version, such as gemini-3-pro or vendor-gemini-4-argon, false otherwise. Set true for Gemini 3+ models served under IDs without the version.")),
	}, D("Compatibility settings for the Google Generative AI API."), Opt{"additionalProperties", true})
}

// SystemOneCompatSchema is compat-schema.ts SystemOneCompatSchema.
func SystemOneCompatSchema() *Schema {
	return OpenObject([]Prop{
		Optional("imageInput", Union([]*Schema{StringLiteral("assets"), StringLiteral("images"), StringLiteral("state-image-urls")}, D(`How the service takes classifier images. "assets" sends TypeSafe's assets map (PNG and JPEG) and references the images from the state, as TypeSafe and Jev on Workers AI expect. "images" sends Clef's images list of data URLs (PNG, JPEG, and WebP, at most four), as Clef on Workers AI expects. "state-image-urls" places image_url parts before the state, as OpenRouter expects; OpenRouter drops assets without an error. Auto-detected from the provider, baseUrl, and model ID. Classifier models read it from the provider-level compat; models and modelOverrides entries apply to chat models only.`))),
		optionalCompatBoolean("sendImageOptInHeader", D("Whether requests with images send the TypeSafe-Danger-Zone-Images: true header, which TypeSafe's own API requires for its experimental image input. Defaults to true for the typesafe-system-one API unless the model is detected as OpenRouter.")),
	}, D("Compatibility settings for System One classifier APIs."), Opt{"additionalProperties", true})
}

// ProviderCompatSchema is mergeCompatProperties: a property keeps the position of its first schema, and an override replaces its value.
func ProviderCompatSchema() *Schema {
	overrides := []Prop{
		optionalCompatBoolean("supportsDeveloperRole", D("Whether the provider supports the developer role instead of system. Defaults are API-specific.")),
		optionalCompatBoolean("supportsMidConvoSystemMessages", D("Whether the exact model accepts system or developer messages after the conversation has started. When false, later system messages are folded into the leading system message."), Default(false)),
		optionalSessionAffinityFormat(D("Session-affinity header format. Defaults are API-specific or auto-detected.")),
		optionalPromptCacheKeyMode(D("Controls the prompt_cache_key request field for openai-completions and openai-responses: auto keeps each API's default, enabled sends it whenever caching is active, disabled never sends it. Default: auto.")),
		optionalCompatBoolean("supportsLongCacheRetention", D("Whether the provider supports long prompt cache retention. Defaults are API-specific or auto-detected.")),
		optionalCompatBoolean("supportsStrictMode", D("Whether the provider supports strict tool schemas. Defaults are API-specific.")),
		optionalCompatBoolean("supportsOpenAIGrammarTools", D("Whether the provider supports OpenAI custom tools with Lark or regex grammar formats. When false, grammar-constrained tools fall back to normal function tools."), Default(false)),
	}
	// [...new Set(Object.values(CompatSchemasByApi))]: each schema once, in first-key order.
	var groups [][]Prop
	seen := map[string]bool{}
	for _, entry := range CompatSchemasByApi() {
		if !seen[entry.Schema] {
			seen[entry.Schema] = true
			groups = append(groups, propsOf(compatSchemaNamed(entry.Schema)))
		}
	}
	var merged []Prop
	index := map[string]int{}
	duplicates := map[string]bool{}
	for _, group := range groups {
		for _, p := range group {
			if i, seen := index[p.Name]; seen {
				duplicates[p.Name] = true
				merged[i] = p
				continue
			}
			index[p.Name] = len(merged)
			merged = append(merged, p)
		}
	}
	for _, o := range overrides {
		if !duplicates[o.Name] {
			panic("compatibility schema override does not resolve a duplicate property: " + o.Name)
		}
		merged[index[o.Name]] = o
	}
	for name := range duplicates {
		if _, ok := overrideNames(overrides)[name]; !ok {
			panic("duplicate compatibility schema property requires an override: " + name)
		}
	}
	return OpenObject(merged, D("Provider and model compatibility overrides."), Opt{"additionalProperties", true})
}

func overrideNames(props []Prop) map[string]bool {
	out := map[string]bool{}
	for _, p := range props {
		out[p.Name] = true
	}
	return out
}

// propsOf reads the properties of an Object schema back, so schemas compose the way `schema.properties` does in TypeScript.
func propsOf(s *Schema) []Prop {
	properties, _ := s.get("properties")
	required := map[string]bool{}
	if list, ok := s.get("required"); ok {
		for _, name := range list.([]any) {
			required[name.(string)] = true
		}
	}
	var out []Prop
	for _, kv := range properties.(*Schema).kv {
		out = append(out, Prop{Name: kv.K, Schema: kv.V.(*Schema), Optional: !required[kv.K]})
	}
	return out
}

// CompatSchemaEntry is one entry of CompatSchemasByApi: an API and the name of its compat schema.
type CompatSchemaEntry struct{ API, Schema string }

// CompatSchemasByApi is compat-schema.ts CompatSchemasByApi: the compatibility schema of each API whose models accept compat,
// in Pi's key order, without the APIs this fork deleted with their providers.
func CompatSchemasByApi() []CompatSchemaEntry {
	return []CompatSchemaEntry{
		{"openai-completions", "OpenAICompletionsCompatSchema"},
		{"openai-responses", "OpenAIResponsesCompatSchema"},
		{"google-generative-ai", "GoogleCompatSchema"},
		{"typesafe-system-one", "SystemOneCompatSchema"},
	}
}

func compatSchemaNamed(name string) *Schema {
	switch name {
	case "OpenAICompletionsCompatSchema":
		return OpenAICompletionsCompatSchema()
	case "OpenAIResponsesCompatSchema":
		return OpenAIResponsesCompatSchema()
	case "GoogleCompatSchema":
		return GoogleCompatSchema()
	case "SystemOneCompatSchema":
		return SystemOneCompatSchema()
	}
	panic("configschema: no compat schema " + name)
}
