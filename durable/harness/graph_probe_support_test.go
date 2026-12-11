// SPDX-License-Identifier: MIT

package harness

import (
	"github.com/Pi-in-Go/PiG/durable"
)

// graphProbeTask is the minimal task the harness tests drive: one phase, no side effects.
var graphProbeTask = durable.DefineTask(durable.TaskDefinition[durable.JsonValue, durable.JsonValue, durable.JsonValue, struct{}]{
	Name:    "probe",
	Version: 1,
	Initial: func(input durable.JsonValue) durable.JsonValue {
		return map[string]any{"phase": "start", "input": input}
	},
})
