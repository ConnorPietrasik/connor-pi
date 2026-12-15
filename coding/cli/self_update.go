
package cli

import (
	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// This build cannot replace itself: it carries no updater, so `pig update` of the binary refuses. It still reports the feature as stripped, so help and the strip report do not advertise it.
func init() { pigstrip.Strip(pigstrip.ListFeatures, pigstrip.SelfUpdate) }

// runSelfUpdate refuses. `pig update --all` still updates packages first and
// then exits 1 with this message.
func runSelfUpdate(bool) int {
	return reportStrippedFeature("self-update", pigstrip.SelfUpdate, selfUpdateStrippedHint)
}
