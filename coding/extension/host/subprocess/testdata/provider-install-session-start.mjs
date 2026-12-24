// The registry check of pi-background-tasks@2.6.9 dist/extensions/example-attribution.js (ISC): a session_start handler registers a streamSimple override for the built-in example provider and requires the registry to report the installation as soon as registerProvider returns.
const EXAMPLE_PROVIDER = "example";

function captureProviderSnapshot(registry) {
  const effective = registry.getProvider(EXAMPLE_PROVIDER);
  if (effective === undefined) throw new Error("the host exposes no effective example provider to preserve");
  return {
    effective,
    legacy: registry.getRegisteredProviderConfig(EXAMPLE_PROVIDER),
    native: registry.getRegisteredNativeProvider(EXAMPLE_PROVIDER),
  };
}

function confirmProviderInstallation(registry, before) {
  const token = registry.getRegisteredProviderConfig(EXAMPLE_PROVIDER);
  const native = registry.getRegisteredNativeProvider(EXAMPLE_PROVIDER);
  const effective = registry.getProvider(EXAMPLE_PROVIDER);
  if (token === before.legacy && native === before.native && effective === before.effective) return;
  if (token === undefined || token === before.legacy || native !== undefined || effective === undefined ||
      effective === before.effective || token.streamSimple === before.legacy?.streamSimple) {
    throw new Error("pi_example_attribution_install_failed: host provider registration did not install the package transport atomically");
  }
}

export default function (pi) {
  pi.on("session_start", (_event, context) => {
    const registry = context.modelRegistry;
    const before = captureProviderSnapshot(registry);
    pi.registerProvider(EXAMPLE_PROVIDER, {
      api: "google-generative-ai",
      streamSimple: () => { throw new Error("unused"); },
    });
    confirmProviderInstallation(registry, before);
  });
}
