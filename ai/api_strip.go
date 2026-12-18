package ai

// StrippableAPIs lists the APIs a Piglet can strip (strip.apis). A Piglet
// Binary compiles each one's implementation out with the build tag
// pig_strip_<api> (see internal/pigstrip.Tag), and a Piglet that Stock PiG
// runs disables it at runtime. A stripped API's models are not offered
// (OfferedModels), and building a provider for one of them fails.
//
// This fork implements no cloud provider, so every API it does not implement is
// listed here and stripped at init by removed_apis.go. The OpenAI-family APIs a
// local server needs (openai-completions, openai-responses) and pi-messages are
// deliberately absent: they stay offered.
func StrippableAPIs() []API {
	return []API{
		APIAnthropicMessages,
		APIGoogleGenerativeAI,
		APIGoogleInteractions,
		APIMistralConversations,
		APIOpenAICodexResponses,
	}
}
