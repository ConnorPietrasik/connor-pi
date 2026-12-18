//go:build linux

package cli

import ()

const reloadFailureInteractiveProbeNode = `import { appendFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
export default function (pi) {
  const log = (line) => appendFileSync(process.env.RELOAD_PROBE_LOG, line + "\n");
  pi.on("session_start", async (event) => log("start:" + event.reason));
  pi.on("session_shutdown", async (event) => log("shutdown:" + event.reason));
  pi.registerCommand("reloadfail", {
    description: "Reload with a settings file Pi's resource loader rejects, then use the captured pi",
    handler: async (_args, ctx) => {
      writeFileSync(join(process.env.PIG_CODING_AGENT_DIR, "settings.json"), JSON.stringify({ quietStartup: true, prompts: ["file:///a%2Fb"] }));
      try {
        await ctx.reload();
        log("resolved");
      } catch (error) {
        log("rejected:" + error.message);
      }
      try {
        pi.getActiveTools();
        log("live");
      } catch (error) {
        log("stale:" + error.message);
      }
      log("done");
    },
  });
  pi.registerCommand("probe", {
    description: "Use the captured pi",
    handler: async () => {
      try {
        pi.getActiveTools();
        log("probe:live");
      } catch (error) {
        log("probe:stale:" + error.message);
      }
    },
  });
}
`
