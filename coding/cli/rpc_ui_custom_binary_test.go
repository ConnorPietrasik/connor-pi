package cli

import ()

const rpcCustomUIExtension = `export default function (pi) {
  pi.registerCommand("probe", { handler: async (a, ctx) => {
    const value = await ctx.ui.custom((tui, theme, keybindings, done) => {
      process.stderr.write("FACTORY RAN\n");
      done(7);
      return { render: () => [], invalidate() {} };
    });
    ctx.ui.notify("custom=" + String(value), "info");
  }});
}
`
