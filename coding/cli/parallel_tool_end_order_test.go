//go:build !pig_strip_mcp

package cli

import ()

// Pi runs the calls of one assistant message through Promise.all(map) (agent-loop.ts:586-647): each call's tool_execution_end
// follows its own execute promise, so calls whose tools settle back to back end in the order they settled. Eight calls wait on
// timers of equal length that the one event loop creates in call order and fires in call order, so Pi ends them 1..8 on every run.
// PiG reads the eight answers of the extension's runtime in that order and woke the goroutines that waited for them in none:
// the ends came out in a different order on most runs.
const settleOrderExtension = `export default function (pi) {
  pi.registerTool({
    name: "settle_order", label: "settle_order", description: "Wait on a timer, then answer with the call's number",
    parameters: { type: "object", required: ["n"], properties: { n: { type: "number" } } },
    async execute(_id, params) {
      await new Promise((resolve) => setTimeout(resolve, 50));
      return { content: [{ type: "text", text: "settled#" + params.n }], details: {} };
    },
  });
}
`
