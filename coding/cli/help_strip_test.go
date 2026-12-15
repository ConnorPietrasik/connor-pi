// These tests print the help of a stock build to compare it with the help of a build that strips one entry; a build that
// already compiles out the tool search tool has no stock help to print.

package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)


// pig additive (D92): the --tools examples drop whole when one of their tools is stripped, also when the tool carries the + or - modifier of the
// default tools (`pig --tools +tool_search`), so a build without tool search does not show an example for it.
func TestHelpWithoutToolSearchDropsTheToolModifierExample(t *testing.T) {
	const example, comment = "  pig --tools +tool_search\n", "# Add tool search to the default tools\n"
	var stock bytes.Buffer
	printHelp(&stock, false)
	if !strings.Contains(stock.String(), example) || !strings.Contains(stock.String(), comment) {
		t.Fatalf("stock help lacks the +tool_search example:\n%s", stock.String())
	}
	t.Cleanup(pigstrip.Strip(pigstrip.ListExtensions, "tool-search"))
	var stripped bytes.Buffer
	printHelp(&stripped, false)
	if strings.Contains(stripped.String(), example) || strings.Contains(stripped.String(), comment) {
		t.Fatalf("help without tool search keeps its +tool_search example:\n%s", stripped.String())
	}
	if !strings.Contains(stripped.String(), "pig --tools read,grep,find,ls -p") {
		t.Fatalf("help without tool search lost an example that names no stripped tool:\n%s", stripped.String())
	}
	modified := []string{"  pig --tools +write\n", "  pig --tools -write,+read\n"}
	for _, line := range modified {
		if _, keep := stripHelpLine(line); !keep {
			t.Fatalf("stripHelpLine dropped %q with write kept", line)
		}
	}
	t.Cleanup(pigstrip.Strip(pigstrip.ListTools, "write"))
	for _, line := range modified {
		if _, keep := stripHelpLine(line); keep {
			t.Fatalf("stripHelpLine kept %q with write stripped", line)
		}
	}
}
