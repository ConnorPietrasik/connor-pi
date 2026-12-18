//go:build linux

package cli

import (
	"time"
)

// quitHeldWatch is how long a row watches a quit that must be held before it lets the holder go.
const quitHeldWatch = time.Second
