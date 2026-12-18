package cli

import ()

const toolAbortGraceExtension = `export default function (pi) {
  pi.registerTool({
    name: "hang_tool", label: "hang_tool", description: "Ignores its abort signal and never settles.",
    parameters: { type: "object", properties: {} },
    execute: async (_id, _params, _signal, onUpdate) => {
      onUpdate({ content: [{ type: "text", text: "waiting" }], details: {} });
      return new Promise(() => {});
    },
  });
  pi.registerTool({
    name: "coop_tool", label: "coop_tool", description: "Rejects with its own message when its signal aborts.",
    parameters: { type: "object", properties: {} },
    execute: async (_id, _params, signal, onUpdate) => {
      onUpdate({ content: [{ type: "text", text: "waiting" }], details: {} });
      return new Promise((_resolve, reject) => signal.addEventListener("abort", () => reject(new Error("coop_tool stopped by its signal")), { once: true }));
    },
  });
}
`
