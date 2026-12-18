package cli

import (
	"encoding/json"
)

const headlessExtensionStateFixture = `import { appendFileSync } from "node:fs";
export default function (pi) {
  for (const event of ["session_start", "agent_end", "session_shutdown"]) {
    pi.on(event, (_event, ctx) => {
      const entries = ctx.sessionManager.getEntries().map((entry) => entry.type === "message" ? "message:" + entry.message.role : entry.type);
      const usage = ctx.getContextUsage();
      appendFileSync(process.env.STATE_REPORT, JSON.stringify({ event, usage: usage === undefined ? "undefined" : usage, entries }) + "\n");
    });
  }
}
`

type headlessExtensionStateRecord struct {
	Event   string          `json:"event"`
	Usage   json.RawMessage `json:"usage"`
	Entries []string        `json:"entries"`
	parsed  *headlessExtensionContextUsage
}

type headlessExtensionContextUsage struct {
	Tokens        *float64 `json:"tokens"`
	ContextWindow int      `json:"contextWindow"`
	Percent       *float64 `json:"percent"`
}
