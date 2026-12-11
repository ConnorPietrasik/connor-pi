// PiG's version aliases, for packages that cannot import coding.
package coding

import "github.com/Pi-in-Go/PiG/internal/coding/pigversion"

// PigVersion is PiG's release line. Self-update comparisons, release tags, and
// the Piglet compatibility check use it.
const PigVersion = pigversion.PigVersion

// Version is PiG's one displayed version, which `pig --version` reports.
const Version = pigversion.Version
