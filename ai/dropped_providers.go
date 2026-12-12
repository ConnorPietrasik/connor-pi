package ai

// The catalog still carries the rows of providers whose API modules this fork deleted, because
// generatedCatalog indexes them against the embedded record chunks by catalog position. Listing
// them would offer models no provider can serve, so the enumerations skip them.

// droppedProviders are the providers this fork removed together with their API modules.
var droppedProviders = map[string]bool{
	"amazon-bedrock":        true,
	"azure":                 true,
	"cloudflare-ai-gateway": true,
	"cloudflare-workers-ai": true,
	"google-vertex":         true,
}

// providerOffered reports whether a catalog row belongs to a provider this build serves.
func providerOffered(model *GeneratedModel) bool { return !droppedProviders[model.Provider] }

// droppedAPIs are the API ids whose implementation this fork deleted together with their providers. A row, a case or a config that names one has no implementation here.
var droppedAPIs = map[API]bool{
	"azure-openai-responses":  true,
	"bedrock-converse-stream": true,
	"google-vertex":           true,
}
