package cli

import ()

const rpcDialogOverlapExtension = `export default function (pi) {
  pi.registerCommand("probe", { handler: async (a, ctx) => {
    const both = await Promise.all([ctx.ui.select("Pick", ["a1"]), ctx.ui.confirm("Sure", "really?")]);
    ctx.ui.notify("both=" + JSON.stringify(both), "info");
    const pending = ctx.ui.select("Later", ["b1"]);
    const custom = await ctx.ui.custom(() => ({ render: () => [], invalidate() {} }));
    ctx.ui.notify("custom=" + String(custom), "info");
    ctx.ui.notify("later=" + String(await pending), "info");
  }});
}
`
