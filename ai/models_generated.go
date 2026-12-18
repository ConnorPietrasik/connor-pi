package ai

type GeneratedModel struct {
	ID                   string
	Provider             string
	DisplayName          string
	API                  API
	BaseURL              string
	Headers              map[string]string
	Compat               *ModelCompat
	ThinkingLevelMap     map[ModelThinkingLevel]*string
	SamplingParams       map[string]any
	PromptCache          ModelPromptCache
	InputLimits          *ModelInputLimits
	ContextWindow        int
	MaxOutputTokens      int
	InputCostPerMTokens  float64
	OutputCostPerMTokens float64
	CacheReadCost        float64
	CacheWriteCost       float64
	Tiers                []CostTier
	Reasoning            bool
	Capabilities         []string
	Enabled              *bool
	Lab                  string
	Providers            []ModelCatalogProvider
	// Record is the entry's JSON as Pi's catalog data spells it: the model object Pi serializes, member order included. A built-in row holds a three-byte reference (NUL, row index high and low byte) to its record in the compressed chunks of catalog_records/; ResolveCatalogRecord returns the JSON, so no read of it may skip that call.
	Record string
}

// GeneratedModels is the built-in model catalog. This fork ships no built-in provider catalog: every model comes from
// the agent directory's models.json, an extension, or a models store. The slice and the row table stay so the registry
// init and the two arrays sized by the row count keep their shape with no rows.
var GeneratedModels []GeneratedModel

// generatedRows is the empty row table. catalog_records.go and models_catalog_codec.go size fixed arrays by its length.
var generatedRows [0]GeneratedModel
