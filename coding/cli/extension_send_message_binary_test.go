package cli

import ()

const sendMessageExtension = `export default function (pi) {
  pi.registerCommand("probe", { handler: async (a, ctx) => {
    pi.sendMessage({ customType: "note", content: "hello", display: true });
    const entries = ctx.sessionManager.getEntries().map((e) => e.type + (e.customType ? ":" + e.customType : ""));
    process.stderr.write("entries=" + JSON.stringify(entries) + " leaf=" + ctx.sessionManager.getLeafEntry()?.type + "\n");
  }});
}
`

const sendTriggerExtension = `export default function (pi) {
  pi.registerCommand("probe", { handler: async (a, ctx) => {
    pi.sendMessage({ customType: "note", content: "What is 20+22?", display: true }, { triggerTurn: true });
    process.stderr.write("idle=" + ctx.isIdle() + "\n");
  }});
}
`
