package cli

import ()

const rpcToolFlagsProbe = `export default function(pi) {
  for (const name of ["ext_a", "ext_b"]) {
    pi.registerTool({name, label: name, description: name, promptSnippet: "snippet for " + name, parameters: {type: "object", properties: {}}, async execute() { return {content: [{type: "text", text: "ran " + name}]} }});
  }
  pi.registerCommand("dump", {description: "dump", handler: async (_args, ctx) => {
    ctx.ui.notify("ACTIVE:" + JSON.stringify(pi.getActiveTools()) + "\nALL:" + JSON.stringify(pi.getAllTools().map((tool) => tool.name)));
  }});
  pi.registerCommand("enable", {description: "enable", handler: async (_args, ctx) => {
    pi.setActiveTools(["bash", "read", "ext_a", "ext_b"]);
    ctx.ui.notify("ACTIVE:" + JSON.stringify(pi.getActiveTools()) + "\nALL:" + JSON.stringify(pi.getAllTools().map((tool) => tool.name)));
  }});
}
`
