package cli

import ()

const sessionWritesExtension = `export default function (pi) {
  pi.on("session_info_changed", (e) => { process.stderr.write("event " + JSON.stringify(e.name) + "\n"); });
  pi.registerCommand("probe", { handler: async (a, ctx) => {
    const sm = ctx.sessionManager;
    const out = [];
    const before = sm.getBranch().length;
    pi.setSessionName("  spaced  ");
    out.push("name=" + JSON.stringify(pi.getSessionName()) + " sm=" + JSON.stringify(sm.getSessionName()) + " branch+" + (sm.getBranch().length - before) + " leaf=" + sm.getLeafEntry()?.type);
    const target = sm.getBranch().find((e) => e.type === "thinking_level_change");
    pi.setLabel(target.id, "mine");
    out.push("label=" + sm.getLabel(target.id) + " leaf=" + sm.getLeafEntry()?.type + " entries+" + (sm.getEntries().length - before));
    pi.setLabel(target.id, undefined);
    out.push("label=" + sm.getLabel(target.id));
    try { pi.setLabel("no-such-entry", "x"); out.push("unknown=ok"); } catch (e) { out.push("unknown=" + e.message); }
    process.stderr.write(out.join("\n") + "\n");
  }});
}
`
