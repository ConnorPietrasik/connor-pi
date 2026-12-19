package ai

// GeneratedImageModels is the built-in image model catalog. This fork ships no image model: an image model reaches
// GetImageModels only through an extension registration, because readConfig drops a "type" written in models.json.
// The slice stays so GetImageProviders, GetImageModels and internal/codingagent's builtinImageModelsOf keep their
// shape with no rows.
var GeneratedImageModels []ImageModel
