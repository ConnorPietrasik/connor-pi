package ai

// GeneratedClassifierModels is the built-in classifier model catalog. This fork ships no classifier model: a
// classifier model reaches GetBuiltinClassifierModels only through an extension registration, because readConfig
// drops a "type" written in models.json. The slice stays so GetBuiltinClassifierModels and
// internal/codingagent's builtinClassifierModelsOf keep their shape with no rows.
var GeneratedClassifierModels []ClassifierModel
