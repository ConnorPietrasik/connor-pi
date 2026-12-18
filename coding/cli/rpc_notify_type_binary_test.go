package cli

import ()

const notifyTypeExtension = `export default function (pi) {
  pi.registerCommand("probe", { handler: async (a, ctx) => {
    ctx.ui.notify("plain");
    ctx.ui.notify("warned", "warning");
  }});
}
`
