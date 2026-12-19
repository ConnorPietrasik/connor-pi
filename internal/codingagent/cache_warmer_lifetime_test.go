package codingagent

import (
	"testing"
	"weak"

	"github.com/Pi-in-Go/PiG/ai"
)

func scheduledWarmerLifetime(t *testing.T) (*CacheWarmer, weak.Pointer[Session], weak.Pointer[ai.Model]) {
	t.Helper()
	session := NewSession("lifetime", t.TempDir())
	model := newCacheWarmingModels(t).adaptive
	warmer := NewCacheWarmer(nil, session, func() CacheWarmingMode { return "idle" }, nil)
	warmer.Start(warmRequest(model, ai.StreamOptions{}), alwaysCurrent)
	return warmer, weak.Make(session), weak.Make(model)
}
