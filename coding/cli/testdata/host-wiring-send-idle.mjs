// host-wiring-send-idle.mjs sends a message that starts a run from its
// session_start handler, blocks for a while without awaiting anything, and
// records the ctx.isIdle() it reads then.
import { appendFileSync } from "node:fs";

export default function hostWiringSendIdle(pi) {
  pi.on("session_start", (_event, ctx) => {
    pi.sendMessage({ customType: "probe", content: "What is 20+22?", display: true }, { triggerTurn: true });
    // A busy wait, as time.sleep is in Python: nothing awaits between the send and the read, so no host call can answer it in between.
    const until = Date.now() + 1500;
    while (Date.now() < until) {}
    appendFileSync(process.env.WIRING_REPORT, JSON.stringify({ event: "idle", sync: ctx.isIdle() }) + "\n");
  });
}