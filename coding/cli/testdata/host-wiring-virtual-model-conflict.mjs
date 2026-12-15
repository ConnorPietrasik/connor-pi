// host-wiring-virtual-model-conflict.mjs registers a virtual model under the id
// of a physical model that host-wiring-session-actions.mjs registers.
//
// Pi flushes the virtual models extensions queued while they loaded after their
// provider registrations (agent-session-services.ts:158-193), so the flush fails
// with a startup error diagnostic and main.ts exits 1 (main.ts:907-916).
export default function hostWiringVirtualModelConflict(pi) {
  pi.registerVirtualModel({
    provider: "probe",
    id: "probe-model",
    name: "Conflict",
    route: () => ({ model: { provider: "probe", id: "probe-model-2" }, thinkingLevel: "off" }),
  });
}