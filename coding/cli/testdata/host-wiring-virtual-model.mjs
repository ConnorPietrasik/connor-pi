// host-wiring-virtual-model.mjs registers a virtual model while its factory runs
// and reports from session_start whether the Session's model registry has it.
//
// Pi queues the registration until the runner binds (loader.ts:480-490) and
// flushes it in bindCore (runner.ts:497-513), which _buildRuntime runs before
// bindExtensions emits session_start (agent-session.ts:3562, 3194).
import { appendFileSync } from "node:fs";

const log = (record) => appendFileSync(process.env.WIRING_REPORT, JSON.stringify(record) + "\n");

export default function hostWiringVirtualModel(pi) {
  pi.registerVirtualModel({
    provider: "router",
    id: "auto",
    name: "Auto",
    route: () => ({ model: { provider: "probe", id: "probe-model" }, thinkingLevel: "off" }),
  });
  pi.on("session_start", (_event, ctx) => {
    const found = ctx.modelRegistry.find("router", "auto");
    log({ event: "virtual_model", value: found == null ? null : found.id });
  });
}