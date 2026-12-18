package cli

import ()

const rpcPromptEventOrderExtension = `export default function (pi) {
  pi.on("ui_prompt_start", (event, ctx) => { ctx.ui.notify("start " + event.kind, "info"); });
  pi.on("ui_prompt_end", (event, ctx) => { ctx.ui.notify("end " + event.kind, "info"); });
  pi.registerCommand("probe", { handler: async (a, ctx) => {
    const custom = await ctx.ui.custom(() => ({ render: () => [], invalidate() {} }));
    ctx.ui.notify("custom=" + String(custom), "info");
    const picked = await ctx.ui.select("Pick", ["a1"]);
    ctx.ui.notify("picked=" + String(picked), "info");
  }});
}
`
