// SPDX-License-Identifier: MIT

package ai

import "strings"

// firstNonEmptyString returns the first value with content, trimmed, or "".
func firstNonEmptyString(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
