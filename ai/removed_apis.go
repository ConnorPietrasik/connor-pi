package ai

// The cloud APIs this fork does not implement are recorded as stripped at init.
// That is the one place a built-in goes away: every registry that offers a
// built-in asks pigstrip.Has, so a stripped API's models are offered nowhere
// (--list-models, /model, the --models scope, the startup default, RPC and the
// extension model registry), its provider is no login provider
// (ProviderStripped, api_key_providers.go), and building one reports the strip
// instead of reaching a network.
//
// The catalog lists no provider at all, so there is no model row here to hide:
// the strip is what refuses these APIs when a request names one directly, and
// what keeps them out of a registry an extension populates.
//
// The OpenAI-family APIs a local server needs (openai-completions,
// openai-responses) and pi-messages are deliberately not stripped.

import "github.com/Pi-in-Go/PiG/internal/pigstrip"

// removedAPIs are the APIs with no provider built for them in this fork.
var removedAPIs = []API{
	APIAnthropicMessages,
	APIGoogleGenerativeAI,
	APIGoogleInteractions,
	APIMistralConversations,
	APIOpenAICodexResponses,
}

func init() {
	for _, api := range removedAPIs {
		pigstrip.Strip(pigstrip.ListAPIs, string(api))
	}
}
