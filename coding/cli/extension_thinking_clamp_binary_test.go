package cli

import ()

const thinkingClampExtension = `export default function (pi) {
  pi.registerCommand("probe", {
    handler: async (args) => {
      pi.setThinkingLevel(args);
      process.stderr.write("thinking=" + pi.getThinkingLevel() + "\n");
    },
  });
}
`
