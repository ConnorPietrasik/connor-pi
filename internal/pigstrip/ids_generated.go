// Strip ID table, read from the registrations. Edit by hand: the generator that produced it was removed with the Piglet packages.

package pigstrip

// knownIDs are the stable IDs each strip list may name, read from the registrations.
var knownIDs = map[string][]string{
	ListTools: {
		"bash",
		"edit",
		"find",
		"grep",
		"ls",
		"read",
		"write",
	},
	ListCommands: {
		"/bug",
		"/clone",
		"/compact",
		"/copy",
		"/debug",
		"/export",
		"/fork",
		"/hotkeys",
		"/import",
		"/model",
		"/name",
		"/new",
		"/quit",
		"/reload",
		"/resume",
		"/scoped-models",
		"/session",
		"/settings",
		"/thinking",
		"/tree",
		"/trust",
	},
	ListExtensions: {
		"mcp",
		"sprite",
		"tool-search",
	},
	ListAPIs: {
		"anthropic-messages",
		"google-generative-ai",
		"google-interactions",
		"pi-messages",
	},
	ListFeatures: {
		"extension-sdk-go",
		"extension-sdk-lisp",
		"extension-sdk-python",
		"extension-sdk-rust",
		"mermaid",
		"node-extensions",
		"prompt-templates",
		"self-update",
		"skills",
		"syntax-highlight",
		"themes",
	},
}
