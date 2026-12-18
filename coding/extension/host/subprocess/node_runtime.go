package subprocess

import (
	"context"

	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// pig additive (D92): PiG carries no embedded Node runtime, so TypeScript and JavaScript extensions report the strip error instead of loading. The node-extensions feature stays in the strip vocabulary because a Piglet Binary's strip list names it and pig extension init reports it.
func init() { pigstrip.Strip(pigstrip.ListFeatures, pigstrip.NodeExtensions) }

func extractNodeRuntime(string) error { return errNodeExtensionsStripped() }

func nodeRuntimeUnavailable() error { return errNodeExtensionsStripped() }

func ensureNodeRuntime(context.Context) (string, error) { return "", errNodeExtensionsStripped() }
