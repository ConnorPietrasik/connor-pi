package ai

import (
	"fmt"
	"strings"
)

// .upstream/v0.87.1/packages/ai/test/total-tokens.test.ts:35-45
func totalTokensSystemPrompt() string {
	lines := make([]string, 50)
	for i := range lines {
		lines[i] = "Lorem ipsum dolor sit amet, consectetur adipiscing elit. Sed do eiusmod tempor incididunt ut labore et dolore magna aliqua. Ut enim ad minim veniam, quis nostrud exercitation ullamco laboris."
	}
	return fmt.Sprintf("You are a helpful assistant. Be concise in your responses.\n\nHere is some additional context that makes this system prompt long enough to trigger caching:\n\n%s\n\nRemember: Always be helpful and concise.", strings.Join(lines, "\n\n"))
}
