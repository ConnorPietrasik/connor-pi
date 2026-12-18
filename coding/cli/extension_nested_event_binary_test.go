package cli

import ()

const nestedEventExtension = `export default function (pi) {
  pi.on("session_info_changed", (e) => { process.stderr.write("event " + e.name + "\n"); });
  pi.on("thinking_level_select", (e) => { process.stderr.write("event " + e.level + "\n"); });
  pi.registerCommand("probe", {
    handler: async (args) => {
      if (args === "name") pi.setSessionName("x");
      else pi.setThinkingLevel("high");
      process.stderr.write("tools " + pi.getActiveTools().length + "\n");
    },
  });
}
`
