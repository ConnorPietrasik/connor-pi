// SPDX-License-Identifier: MIT

package toolsearch

import (
	"github.com/Pi-in-Go/PiG/durable"
)

type oracleAPI struct {
	durable.ToolExecutionApi
	deferred []*durable.ToolRegistration
}
