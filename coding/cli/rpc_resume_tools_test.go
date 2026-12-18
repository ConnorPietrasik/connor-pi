package cli

import ()

const resumeToolsExtension = `export default function (pi) {
  pi.registerTool({ name: "opt_tool", label: "Opt", description: "Optional tool.", parameters: { type: "object", properties: {} },
    defaultActive: false, execute: async () => ({ content: [{ type: "text", text: "ok" }] }) });
  pi.registerCommand("enable-opt", { description: "enable opt_tool", handler: async () => { pi.setActiveTools([...pi.getActiveTools(), "opt_tool"]); } });
}
`
