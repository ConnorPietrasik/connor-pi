// SPDX-License-Identifier: MIT

package docsdrift

var intentionalOmissions = map[string]map[string]string{
	"models.md": {
		"Choose a connection": "PiG connects providers through its own provider catalog and /login flow, so the upstream connection chooser does not apply; the page describes PiG's connections instead.",
		"Authenticate":        "PiG authentication differs from Pi's (its own credential store and /login flow); the page documents PiG's, so the upstream section is intentionally not kept.",
		"Troubleshooting":     "PiG's page names this section \"Common errors\" and lists PiG's own failure cases.",
	},
}
