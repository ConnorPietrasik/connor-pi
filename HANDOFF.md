# HANDOFF — Phase 4 (cloud providers) + the upstream test surface are cut; Phase 5 (docs) next

The upstream-parity work is committed as `5b553d21b` ("More cuts", 1028 files, ~196,700
deletions). The current uncommitted diff is the fourth pass below. Nothing is committed by the
assistant; the user reviews with `git status` and commits phases himself.

State: **`go build ./...` clean, `go vet ./...` clean** (only the pre-existing
`third_party/sqlite/*` `unsafe.Pointer` noise, filtered from every check), `gofmt -l` clean outside
`third_party`, and **`go test ./...` run to completion twice**:

| | failing packages | failing top-level tests | cloud-named |
|---|---|---|---|
| before the parity cut | 65 | 588 | 14 |
| after the parity cut (`5b553d21b`) | 29 | 122 | 0 |
| after the fourth pass | **24** | **75** | **0** |

What is left is not the cut: 22 tests need process-group or sub-millisecond timing this container
does not give, 15 need `sbcl`, 10 need the Node SDK at runtime, 7 need `tmux`/`Xvfb`, 4 need the
oracle's npm testdata, 3 need `.github/workflows` (never committed), 2 are the pinned `zstd`, 3 are
Phase 5 docs drift, 2 are a timing/alloc baseline, 2 are a pre-existing panic. Details under
"What is left, and why".

Working tree: 45 entries in `git status --porcelain`, 38 files changed, ~2900 deletions.

**Before any tool that reads the git index, `git add -A`.** Phase 4 and this pass deleted files with
plain `rm`, so the index still lists them. `automation/release/set-version` fails on
`read ai/providers/bedrock/testdata/go.mod: no such file` for exactly that reason.

---

## What this pass did on top of the previous handoff

### The catalog gap is closed

`ListProviders()` and `ListModels(provider)` now drop the removed providers
(`ai/registry.go`, via `droppedProviders` in `ai/dropped_providers.go`). Before this, only the two
whole-catalog enumerations filtered them, so `ReachableProviders()` (the model picker and
`pig auth`), `remoteCatalogProviderIDs` (the remote catalog overlay), `BuiltinProviders()`,
`internal/codingagent/auth_filter.go` and `coding/cli/help_strip.go` all still saw `azure`,
`amazon-bedrock`, `google-vertex` and the two Cloudflare providers, and `ListModels("azure")` still
returned its rows.

`ai/dropped_providers.go` also gained `droppedAPIs` (`azure-openai-responses`,
`bedrock-converse-stream`, `google-vertex`), which is how a test skips a catalog row of a deleted
API.

### Production code cut

- `ai/provider_constructors.go`, `ai/provider_catalogs.go`, `ai/known_provider.go`: the
  `AmazonBedrock*`, `Azure*`, `Cloudflare*`, `GoogleVertex*` constructors, catalog functions and
  `KnownProvider` constants are gone.
- `ai/optional_api.go` **deleted**. With `optionalAPIs` empty (Phase 4) `RegisterOptionalAPI` could
  only panic, `NewOptionalAPIProvider` could only fail and `responseErrorStatuses` was always empty,
  so `NormalizeProviderError` no longer asks for a status.
- `ai/auth_env_keys.go`: the `azure`, `google-vertex` and `cloudflare-*` rows, `envAuthenticated`,
  `discoverVertexADCCredentials` and the `os`/`path/filepath` imports are gone; `ai/compat.go` lost
  `hasResolvedCloudflareAuth`, the `cloudflare-` prefix branch and the ambient-marker check.
- `ai/openai.go`, `ai/openai_responses.go`: the `cf-aig-authorization` branches, the dead
  `OpenAIConfig.requestModel` field (nothing set it) and the Cloudflare/Azure comment references.
- `ai/auth_providers.go`: `vertexADCPath`, `cloudflareAccountID`, the `"azure"` display name.
- `ai/types.go`: `BedrockThinkingDisplay` and `StreamOptions.Region`, `.Profile`, `.Project`,
  `.Location`, `.BearerToken` — **exported API removed**; nothing in the tree read them.
- `ai/google.go`, `ai/google_wire.go`: `geminiVertexWire`, `googleVertexToolCallCounter`,
  `geminiWireDialect.functionResponsePart` and `geminiWireFor` (replaced by `&geminiAPIWire`, and
  `geminiRequest.wireBody()` takes no API any more).
- `internal/codingagent`: the five `DefaultModelPerProviderOrder` rows, the Bedrock login-dialog
  details block in `interactive_api_key_login.go`, and the stale resolver comments in `auth_filter.go`,
  `model_registry.go`, `radius_models.go`.
- `internal/requestvalidity/wire.go`: the `Bedrock` contract and the `azure-openai-responses` /
  `google-vertex` API cases.
- `coding/model.go`: **the `ai.APIMistralConversations` case was deleted by mistake in Phase 4**
  alongside the two cloud cases; it is restored. Without it every Mistral model fell through to
  `apiRegistryProvider` and `BuildModel` stopped reporting the strip.
- `coding/interactive…`: none. `coding/cli/help_upstream.txt` lost its 13 `AZURE_OPENAI_*`,
  `CLOUDFLARE_*` and `AWS_*` rows, and `automation/gen/gen-help.sh` now filters them with
  `grep -Ev '^  (AZURE_OPENAI|CLOUDFLARE|AWS)_[A-Z0-9_]+ +'` so a regeneration keeps them out.

### `third_party/awssdk` deleted (handoff item 6)

`ai/temperature_test.go` and `ai/stream_upstream_test.go` were its only importers (type assertions on
`*bedrockruntime.ConverseStreamInput` that can never match now); both lost the branch and the import,
`ai/stream_upstream_test.go` also lost its five `bedrockSpecial` sites and skips rows whose API is in
`droppedAPIs`. Then the 2.6 MB tree went, with its entries in `automation/perf/linked-packages.toml`
(9 packages, including `golang.org/x/oauth2/google/externalaccount`), `.gitleaks.toml`
(`v4Internal\.AmzSignedHeadersKey`), `automation/ci/allocbase/{main.go,baseline.toml}`,
`automation/ci/perflint/baseline.toml`, `automation/ci/race-packages.txt` and
`test/testdata-provenance.toml`. `automation/ci/perflint` passes, which it only does when the
baseline has no stale entry.

### Test surgery

Deleted whole files (each was entirely about a cut provider):
`internal/codingagent/{auth_cloudflare_env,auth_filter_bedrock,provider_login_vertex,login_dialog_acceptance}_test.go`,
`coding/{cloudflare_build_model,cloudflare_compat_upstream,cloudflare_runtime,model_bedrock_diagnostics,session_prompt_bedrock_auth}_test.go`,
`coding/cli/{rpc_bedrock_observation,rpc_azure_observation,rpc_bedrock_pool,strip_runtime_outcomes_vertex}_test.go`,
`coding/extension/host/subprocess/port_wave_12_cloudflare_ai_binding_test.go`,
`ai/provider_auth_upstream_test.go`'s two hollow cloud tests (the file now only holds
`providerTestAuthContext`), and the six orphan `ai/testdata/{azure,compat_cloudflare,google_vertex,codex_vertex}_*.mjs`.

Rows removed from shared tests: `internal/codingagent/auth_filter_test.go`,
`auth_stored_empty_key_test.go`, `login_acceptance_test.go`, `login_empty_key_runtime_test.go`
(now one case), `model_registry_test.go`, `model_registry_request_env_test.go`,
`ai/google_prefixed_ids_test.go`, `ai/google_tool_choice_{option,wire}_test.go`,
`ai/openai_completions_instruction_role_test.go`, `ai/tool_call_without_result_cases_test.go`,
`coding/{model_strip,model_test,model_registry_dynamic_upstream}_test.go`,
`coding/cli/{native_model_constructor,provider_bridge_strip}_test.go`,
`internal/requestvalidity/requestvalidity_test.go`,
`internal/modelgen/crosscheck_test.go` (`TestCloudflareBaseURLsMatchAI` was an empty shell).

New untracked files that need `git add`:

| File | Why |
| --- | --- |
| `ai/dropped_providers.go` | `droppedProviders`, `providerOffered`, `droppedAPIs` |
| `ai/first_non_empty.go` | `firstNonEmptyString`, rescued from the deleted `azure_openai_responses.go` |
| `ai/zz_payload_support_test.go` | `captureUpstreamPayloadCall` |
| `coding/zz_compat_transport_support_test.go` | `compatTransport` (was `cloudflareCompatTransport` in the deleted `cloudflare_compat_upstream_test.go`; three files use it) |
| `coding/zz_vertex_rows_support_test.go`, `coding/cli/zz_vertex_rows_support_test.go` | `whenVertex[T](...T) []T { return nil }`, still spliced into two upstream tables |

Counts and expectations that had to move with the cut: `ai/register_builtins_test.go` (8 → 7
registered APIs), `coding/extension/api_type_test.go` (10 → 7 known APIs),
`ai/transcript_borrow_test.go` (`len(apis) < 10` → `< 7`),
`coding/piglet/internal/genstripids/main_test.go` and `coding/pigletbuild/strip_test.go`
(`bedrock-converse-stream` → `mistral-conversations`), `ai/registry_allocation_test.go` (the `want`
side now applies `providerOffered`), `internal/codingagent/model_registry_available_mixed_test.go`
(skips rows `OfferedGeneratedModels` drops, or it picks a provider that no longer exists),
`ai/google_fetch_option_shapes_test.go` (the "2 calls" became `len(apis)`).

Two Phase 4 test edits had dropped load-bearing lines; both are fixed:
`google_prefixed_ids_test.go` had lost `Compat: compat` (two subtests inverted) and
`google_fetch_option_shapes_test.go` had lost the Vertex row but kept `!= 2`.

`//go:build !pig_strip_google_vertex` is gone from the 12 files that still carried it; the ID is no
longer in `internal/pigstrip/ids_generated.go`.

Docs cut: `internal/pigdocs/content/providers.md` (the five table rows, the cloud-credentials
sentences, the whole "Cloud providers" section; Radius is now its own `##` section, and the
credential-`env` example uses `ANTHROPIC_WORKSPACE_ID`), and `docs/testing/live-secrets.md` (the
Azure/Vertex/Cloudflare/AWS rows, the Bedrock bullet, the `BEDROCK_EXTENSIVE_MODEL_TEST` example).

---

### Second half of the pass (after the first handoff rewrite)

Test-driven follow-ups, all verified by a targeted `-run`:

- `ai/openrouter_variants_test.go`: the expected whole-list count now applies `providerOffered`
  (2207 entries, not 2543).
- `ai/auth_test.go`: the `cloudflare-ai-gateway` auth-status row.
- `ai/google_stop_reason_continuation_upstream_test.go`: the expected fetch count is `len(apis)`.
- `ai/request_validity_test.go`: **the Codex row needs its mapping back.** The shared Responses module
  checks its body under `APIOpenAIResponses` (`ai/openai_responses.go:1793`), so the test must map
  `openai-codex-responses` to that name; Phase 4 deleted the mapping and the row failed.
- `coding/cli/model_resolver_defaults_upstream_test.go`, `internal/codingagent/request_auth_provider_names_test.go`:
  the cloud rows of the default-model and provider-name tables.
- `coding/cli/strip_runtime_outcomes_test.go`: re-targeted from `google-vertex` to
  `mistral-conversations` (the only strippable API left) — its Piglet fixture named a strip ID that
  no longer exists, so `pig` refused the Piglet.
- `internal/modelgen/providers/v161_catalog_rules_test.go`: the Bedrock `canonical_id` and Workers AI
  `requiresNonNullAssistantContent` cases.
- `coding/cli/testdata/piglet-inventory/{pig-bolt,pig-standard}.txt` regenerated with
  `-update-piglet-inventory`; the diff is exactly the two removed `apis.*` rows.

**configschema cut.** `BedrockCompatSchema` and the `azure-openai-responses`,
`bedrock-converse-stream`, `google-vertex` and `cloudflare-workers-ai-system-one` entries of
`CompatSchemasByApi` are gone, `make generate-schemas` re-rendered `docs/schemas/models.schema.json`
and `docs/site/docs/models-configuration.md`, and with them `supportsReasoningReplay` leaves the
user-facing schema. That flag had no reader left, so `OpenAICompletionsCompat.SupportsReasoningReplay`
is gone too: `ai/openai.go`, the merge in `ai/openai_compat_objects.go`, the one row of
`ai/models_generated.go` that set it, and the `cmd/gen-models` emitter.

**rpc33 observation harness cut.** `coding/testdata/rpc33-observation/providers/{azure-openai-responses,bedrock-converse-stream}/`
are deleted, `server.mjs` lost its `frames.mjs` import, both API cases and the eventstream
content-type branch, `drive.mjs` lost its Bedrock base-URL and `AWS_BEDROCK_*` branches, and
`pi-start.json` lost both entries. `node --check` and `json.load` pass on what is left.

## Third pass: the upstream-tracking test surface is gone

The owner's call was to stop tracking upstream, so the oracle half of the suite came out too. The
cut was driven by **observed failures, not filenames** — a sample of 400 `*_upstream_test.go` and
300 `*_oracle_test.go` files split roughly 60/40 between hermetic ports that verify PiG's own
behaviour and genuine parity tests, so a filename rule would have deleted a third of the tool- and
wire-level coverage.

Method: parse `go test ./...` output into failing test names, take the 605 that are
upstream/oracle/cloud by behaviour, and remove them with an AST tool rather than regex
(`/tmp/rmfuncs`: `rmfuncs <file> <name,…>` deletes whole top-level declarations with their doc
comments and gofmts the result). 299 test files went entirely, 207 functions came out of shared
files. Hermetic tests that passed were left alone, and so were the tool-, wire- and
core-functionality tests.

Repairing the fallout needed three kinds of fix:

- **Rescued helpers.** Kept tests call helpers that lived in a deleted oracle file
  (`invalidFileURLMessage`, `sharedModel`/`mustTools`/`wireDifference`, `recordingProvider`,
  `mdLink`, `treeOracleNode`, …). They now live in `zz_removed_support_test.go` (one per package:
  `ai`, `coding/cli`) and, where a whole table was needed, the defining file was restored from HEAD
  with its tests stripped (`coding/extension/host/subprocess/runtime_node_identity_patches_test.go`,
  `test/docs-drift/links_test.go`, `test/pipeline-diff/session_ops_test.go`, `tui/*_oracle_test.go`).
- **Parity tables that name deleted tests.** `internal/codingagent/startup_ui_theme_test.go` builds a
  map of test functions to re-run under terminal themes; six of its entries named parity tests, so
  the entries went, not the file.
- **Tests of deleted scaffolding.** `env/daemon_watch_window_test.go` tested a watch-window helper
  that only existed for oracle tests; it went with it.

### The one tool bug worth recording

The first import-pruning pass matched any line starting with `import ` and dropped it when the name
looked unused. Seven test files embed JS/TS in Go **raw strings**, and those `import { … } from …`
lines are not Go imports — they were deleted from inside the string literals
(`runtime_node_sdk_vendor_test.go`, `node_loader_test.go`, `runtime_node_extension_api_test.go`,
`node_module_loading_test.go`, `chord/nextnode/plugins/plugins_node_test.go`,
`env/host_key_error_cause_test.go`, `tui/markdown_cjk_test.go`). Six were repaired by reinsertion;
`runtime_node_extension_api_test.go` was restored from HEAD and redone.

Detection: `/tmp/rawranges` (go/scanner) prints the raw-string line spans of a file; diff them
against the removed lines. **Never prune imports by line pattern — only by the compiler's verdict,
and only inside the top `import (` block.**

Also note `math/rand/v2`, not `math/rand`: this repo's fixtures use `rand.NewPCG` and `IntN`.

## Fourth pass: the tests that needed the deleted `test/parity` tree

The owner's own commits removed `test/parity/` (`37d1c5784`, 4685 files) and most of the
upstream-checking machinery (`d4846069b`), but tests still reached into it: 79 test files reference
`test/parity`, and 46 more read the installed Pi package under `extensions/sdk-ts/node_modules`.

Method: for every test that failed, check whether its file depends on `test/parity`, the installed
oracle, or `sbcl`, and cut those. 15 files went whole and 12 lost single tests; three more files
(`session_replaced_getters_test.go`, `session_entry_utf16_test.go`, `w3_pi_test.go`) went with the
`replaced2860Fixtures` / `piDirectoryNode` helpers they had been sharing.

Deliberately **kept** despite tripping the same scan, because the match was a false positive:
`test/docs-drift/env_vars_test.go` and `internal/yaml12/v3_differential_test.go` list `node_modules`
in a walk's skip set, and `automation/ci/fixtureguard/main_test.go` names `test/parity/...` paths in
a unit-test table.

Two stale references to a deleted test also had to go:

- `automation/perf/timing-gates.json` still listed `./internal/codingagent
  TestPiSharedFilesConcurrentWriters`, which `TestTimingGatesAreListed` rejects.
- `ai/catalog_unchanged_entry_test.go` walked every catalog entry, including
  `amazon-bedrock/global.moonshotai.kimi-k3` whose API is gone; it now drops them with
  `providerOffered`, as `openrouter_variants_test.go` and `registry_allocation_test.go` already do.
- `automation/ci/fixtureguard/allowlist.go` still allowed a home path in
  `test/parity/scenarios/extensions-runtime/testdata/ext/overlay-qa-tests.ts`, a fixture that no
  longer exists.

### k8sbench: a skip guard, not a cut

`bench/k8s/cmd/k8sbench` failed 11 tests with "k8sbench has no pins for Pi's coding agent built from
commit ". The cause is not a broken pin: `committedPiPin()` reads `PIG_PI_REF`, `PIG_PI_COMMIT`,
`PIG_PI_PACKAGE_VERSION` and `PIG_PI_VERSION`, and `pireference.go` documents that "nothing is
committed" — an unset pin leaves the reference unconfigured. The Pi agent is also the **baseline arm
of four of the eight benchmark profiles** (`overhead-pi`, `longhistory`, `session-scale-context`,
`session-scale-entries`), so deleting it would remove the comparison those profiles exist to make.

So the 11 tests now call `requirePiReference(t)` (end of `pireference_test.go`), which skips when the
pin is the zero value. If the owner wants the upstream agent out of the benchmark, delete
`pireference.go`, the `sourceAgentPins`/`publishedAgentPins` tables and `piAgentCLI` in `bundle.go`,
the four profiles' `pi` targets, and `pireference_test.go` — that is a product change, so it is left
for a decision.

### Verified against HEAD

`TestNodeExtensionSeesPiProcessIdentity` ("pathToFileURL is not defined") looked like a new
regression. A scratch `git worktree` at HEAD fails it identically, so it is pre-existing.

## Dev tools without root: `automation/ci/install-dev-tools.sh`

`automation/ci/install-native-test-packages.sh` owns tmux and Xvfb for a Debian runner and installs
them with apt. A host with no root and no apt has nowhere to go, so `install-dev-tools.sh` fills
that gap from the same `automation/dev/toolchains.lock` the other installers read:

```sh
./automation/ci/install-dev-tools.sh              # tmux + Xvfb + xclip into ~/.cache/pig-dev-tools/<pin>
./automation/ci/install-dev-tools.sh --sbcl       # delegates to install-sbcl.sh (it already owns SBCL)
./automation/ci/install-dev-tools.sh --record     # prints replacement arch-pkg rows when a pool archive rotated
<prefix>/bin/pig-xvfb go test ./internal/nativeplatform/
```

- **tmux 3.5a** is built from the pinned release source through `fetch-pinned.sh`, so the digest is
  checked before it is unpacked; it needs the libevent and ncurses headers.
- **Xvfb and xclip** are the 15 `arch-pkg` rows: the minimal closure Xvfb links and execs. The Arch
  pool keeps one build of a package and drops it when the next lands, so those rows rot on the
  mirror's schedule; `--record` re-pins them in one step.
- **`pig-xvfb`** works around Xvfb execing `/usr/bin/xkbcomp` by absolute path, which no
  unprivileged install can write: it runs the command in a private mount namespace
  (`unshare -r --map-root-user --mount`) whose `/usr/bin` is a copy of the system one plus the
  prefix's Xvfb and xkbcomp. Run only display tests under it — the caller's uid maps to root inside,
  so a test that reads the uid would see an answer the host does not give.

With those, `go test ./...` goes from 75 to **64** failing top-level tests: `coding/cli` 19→14,
`test/extension-conformance` 5→1, `internal/evals/evalsuites` 1→0, `internal/jsstring` 1→0,
`coding/extension/host/subprocess` 6→5, plus the X11 clipboard tests under `pig-xvfb`. SBCL comes
from the repo's own installer: `automation/ci/install-sbcl.sh` builds the pinned 2.6.9 into
`~/.cache/pig-sbcl/2.6.9-<pin>` and the Lisp SDK tests pass with it.

`make lint-shell` still fails on `automation/ci/smoke.sh:21` (SC2155), which predates this work.

## What is left, and why

24 packages, 75 top-level tests:

| count | cause |
|---|---|
| 22 | process-group and sub-millisecond timing (`env`, `env/daemon`, `mcp`, `internal/testenv`, `internal/nodespawn`, `internal/codingagent` frame timer) — the container's PID/clock semantics, and they vary run to run |
| 15 | `sbcl` missing: every `...AcrossSDKs` and extension-init/reload test builds the Lisp SDK realization |
| 10 | need the Node SDK or the oracle at runtime (JSON/RPC shutdown writers, `TestNodeSDKBundleRegeneratesExactly`, `TestNodeLibraryBundlesRegeneratesExactly`, `TestMatchAgainstNodeMinimatch`) |
| 7 | `tmux` (3) and `Xvfb` (3) missing, plus one browser test |
| 4 | oracle npm testdata (`internal/typebox` 3, `internal/typebox/engine` 1) |
| 3 | `.github/workflows/` was never committed (`git ls-files .github/workflows` is empty), so `automation/ci/preflight` cannot pass anywhere |
| 3 | Phase 5 docs drift (`bug-ledger.md` documents `PIG_PI_OVERRIDE_TREE`, `README.md` cites `make pin-bump`, `docs/extension-authoring.md` cites the deleted `./test/parity/cmd/sdksurface`) |
| 2 | the pinned `zstd` (`internal/pigdocs`) |
| 2 | timing/alloc baselines under a loaded container |
| 2 | `durable/toolsearch::TestToolSearchRanksAToolByItsName` panics (nil pointer, pre-existing at HEAD) and `internal/nodeerrno` compares against Node 26 |

`automation/ci/test-shard-timings/*.json` and `test-shard-weights.txt` still name deleted tests.
Nothing validates them against the test list — `hermeticcheck/classify.go` only reads them as a
scheduling heuristic — so they are stale data, not a failure.

## Open items, in priority order

1. **`git add -A` before anything that reads the index** (see above). Then re-run
   `go test ./automation/release/...`.
2. **`test/docs-drift/bug_ledger_test.go` is the largest remaining docs-drift gate.** It names tests
   that no longer exist (the cloud ones and now the parity ones), so `docs/bug-ledger.json` and
   `docs/site/docs/bug-ledger.md` still list them. `grep -rn "bug-ledger" Makefile automation/` finds
   no target named `bug-ledger`; the regeneration path is still to be located, and it needs the
   pinned `zstd`.
3. **The remaining upstream scaffolding is still in the tree** and is now unreferenced by tests: the
   `testenv.RequireLiveEnv` / `-tags live` helpers and `docs/testing/live-secrets.md`,
   `test/testdata-provenance.toml`, `cmd/gen-models/testdata/catalog-generation/golden.sha256` with
   `TestCatalogGenerationMatchesPi`, the `test/` parity harnesses (`pipeline-diff`,
   `extension-conformance`, the oracle halves of `docs-drift`), and `coding/testdata/rpc33-observation`.
   Cutting them is the next pass; each needs the same treatment (delete the tests first, then the
   harness, then the docs).
4. **`internal/pigdocs/pages.zst` and its `contentDigest` must be regenerated** after the
   `providers.md` cut: `internal/pigdocs/pigdocs_test.go` fails with
   "contentDigest = … ; content/*.md hash to … ; run go generate ./internal/pigdocs". `go generate`
   needs the pinned zstd, which this container cannot fetch (`fetch-pinned.sh` gets a 401 from
   `ghcr.io/pi-in-go/pig-ci-tools`); the system zstd is 1.5.7 against the pinned 1.5.5, and
   `internal/zstdblob` rejects a frame of another version. Run `make docs-bundle` on a host with
   `automation/ci/install-zstd.sh` working.
5. **`docs/site/docs/*.md` is a generated mirror** of `internal/pigdocs/content` and still carries the
   cloud provider sections and the `#amazon-bedrock` / `#azure-openai` / `#google-vertex-ai` anchors
   that `test/docs-drift` link check reports. `make docs-bundle` writes the pages and then panics
   packing zstd in this container; the 25 pages land, which is enough for the drift tests.
6. **`cmd/gen-models` catalog golden — owner decision.** The five providers' fixture outputs are no
   longer written (`catalog/providers/{amazon-bedrock,azure,cloudflare-ai-gateway,cloudflare-workers-ai,google-vertex}{,.all}.json`,
   `data/{…}.json`), so `TestCatalogGenerationMatchesPi` reports "not generated (Pi writes it)" for
   them, plus three sha256 mismatches on `catalog/models.json`, `catalog/providers.json` and
   `catalog/models.all.json`, which no longer hold the cloud rows. The generator runs here, so the
   golden can be re-baselined to the fork's own output in one step — but that turns a parity
   guarantee into a self-consistency check, so it is the owner's call (or drop the test and its
   fixtures with the catalog parity evidence).
7. **Decisions left to the owner** (all upstream mirrors, none user-visible today):
   - `internal/modelgen`: `azureDeepSeekV4ThinkingLevelMap`, `case provider == "azure"`
     (`family_deepseek.go`) and the `azure-openai-responses` cases in `build.go` /
     `family_openai.go`. The generator has no catalog source in this repo.
   - `extensions/sdk-ts/pi-pin.d.ts` still pins the upstream cloud types
     (`BedrockCompatSchema`, `BedrockOptions`, …).
   - `internal/pigdocs/content/divergences.md` D116, D195, D196 describe Bedrock behavior that no
     longer exists; `docs/parity/DIVERGENCES.md` is their source.
8. **Vendored Pi TypeScript shims still carry the cloud provider modules** under
   `coding/extension/host/subprocess/runtime-node/shims/pi-dist/pi-ai/{providers,api}/`
   (`amazon-bedrock.js`, `azure.models.js`, `cloudflare-*.js`, `google-vertex.js`). **Trap:** that
   tree is the runtime Pi TS extensions execute — cut only the provider modules, keep the loader.
   Untouched, and **not verifiable in this container**: `runtime_node_vendor_manifest_test.go`
   regenerates `shims/vendor-manifest.json` with `node automation/gen/vendor-node-manifest.mjs
   <shims> <pinned-packages> <out>`, and the pinned package is not installed. To do it elsewhere:
   delete `pi-ai/providers/{amazon-bedrock,azure,cloudflare-auth,cloudflare-ai-gateway,cloudflare-stream,cloudflare-workers-ai,google-vertex}{,.models}.js`,
   `pi-ai/api/{azure-openai-config,azure-openai-responses,azure-openai-responses.lazy,bedrock-converse-stream,bedrock-converse-stream.lazy,cloudflare,cloudflare-ai-binding,cloudflare-workers-ai-system-one,cloudflare-workers-ai-system-one.lazy,google-vertex,google-vertex.lazy}.js`
   and `pi-ai/providers/data/{amazon-bedrock,azure,cloudflare-*,google-vertex}*.json`, then re-point
   `pi-ai/providers/all.js`, `pi-ai/env-api-keys.js`, `pi-ai/providers/compat-schema.js` and
   `pi-ai/utils/retry.js`, and re-run `make vendor-pi-dist`. A TS extension that imports a cut module
   then fails at import, which is the point.
9. **Startup and size budgets carry new headroom** now that the AWS SDK is unlinked:
   `coding/cli/startup_alloc_budget_test.go` (comment updated, numbers not re-measured),
   `automation/perf/ratchet.toml` (its default ceilings were last lowered when Bedrock stopped
   linking) and `automation/ci/allocbase/baseline.toml`.
10. `bench/k8s/` still tells users to run the deleted `python3 automation/pin/pin.py install-oracle`
    (`bundle.go:611`, `pireference.go:43-59,194,283`, `image/build.sh:29`) — stale advice, compiles
    fine, pre-existing from Phase 3. Its tests also fail on "k8sbench has no pins for Pi's coding
    agent built from commit".
11. `internal/codingagent/model_registry_thinking_budget_test.go` and a few other tests still use
    `"bedrock"` as an arbitrary Vercel-gateway route string; harmless, rename if the sweep continues.

## Still to do after Phase 4 (unchanged plan)

- **Phase 5 — docs/release surface**: `docs/parity/`, `docs/bug-ledger.json`,
  `docs/knowledge-graph/`, README badges (Pi pin, parity coverage, X, Reddit), `CITATION.cff`,
  `REUSE.toml`, `NOTICE`, `THIRD_PARTY_NOTICES.md` (the AWS SDK removal touches these), plus the
  7 `test/docs-drift` failures.
- **Phase 6 — modules/distribution**: drop the `apps/piggy` submodule (`.gitmodules` →
  `Pi-in-Go/piggy`), prune `go.work` (keep `extensions/sdk`, `piglets/pig-bolt`),
  `automation/release/npm` if `@pi-in-go/pig` is not published.

## Hard-won rules for whoever continues

- **Never run `go mod tidy` or `go work sync`.** `go.mod` carries a load-bearing pin with a comment
  saying both commands drop it:
  ```
  // golang.org/x/oauth2/google imports cloud.google.com/go/compute/metadata. Without this
  // pin viper v1.12.0 selects compute v1.6.1, which still ships that package, and the
  // import is ambiguous with the split-out metadata module. go mod tidy drops the pin;
  // restore it.
  cloud.google.com/go/compute v1.24.0 // indirect
  ```
  (The comment is now about a dependency nothing links; the pin is still needed to build.)
- **`go vet ./...` does not compile tagged tests.** Loop with
  `go vet -tags live ./ai/ ./coding/` and `go vet -tags integration ./test/integration/` too. Two
  failures there are **pre-existing at `2216208b9`**, not from the cut: `loadAnthropicAcceptanceCases`
  is undefined in `ai/port_wave_13_anthropic_{eager_tool_input,long_cache_retention}_e2e_test.go`,
  and `systemConfig` in `test/integration/deterministic_provider_harness_test.go`.
- **Work compiler-driven, then run the tests.** Compiler-driven editing is what lost the Mistral case
  in `coding/model.go` and `Compat:` in `google_prefixed_ids_test.go`: both compiled.
- **Bulk regex line-deletion corrupts Go.** Multi-line composite literals, `case` bodies and
  `if/else` branches break when a line holding a dead symbol is deleted on its own. Recover with
  `git checkout HEAD -- <file>` and redo the edit with **brace matching** from the enclosing
  `{` / `case` / `t.Run(` — never by line.
- **`ai/zz_upstream_helpers_test.go` is `package ai` and must not import `github.com/Pi-in-Go/PiG/ai`**
  (import cycle in test).
- `ai/marshaler_census_test.go` + `ai/unmarshaler_census_test.go` were restored in Phase 3 and still
  say they scan `ai/providers/bedrock`; they scan `.` and `../agent`. The comment is stale.
- `make test` / `make check-core` drag in `parity-deps` → `make upstream-mirror` → npm-installs
  pinned Pi tarballs, which fail here (`EINTEGRITY` on a corrupted cached tarball). Use
  `go build ./... && go vet ./... && go test ./...` and `make smoke`.

## One measurement left open

`ai/failure_response_allocs_norace_test.go` reads `allocs/op google = 218` against the recorded 219,
five runs running. It is **not** the cut: putting the five `StreamOptions` string fields back did not
move it, and the test's own comment records 218 as the value "in most processes" with 219 the
post-GC outlier. A HEAD comparison is impossible — `ai`'s test package does not compile at
`2216208b9` (`zz_upstream_helpers_test.go` is `package ai` and imports `…/ai`). Measure it on the lab
host before touching the number.

## Environmental failures (not the cut; do not chase them)

`.upstream/` was deleted in Phase 2, so every oracle test fails at run time (`Pi oracle: exit status 1`,
`node: exit status 1`, `no such file or directory … .upstream/...`). Also missing or wrong here:
`extensions/sdk-ts/node_modules/@earendil-works/pi-coding-agent`, `sbcl`, `tmux`, `Xvfb`, a `zstd`
binary, and Node is v26.13.1 against the pinned 24.22.2. `internal/testenv`, `test/perfgate`
(263 s), `coding/cli` (1036 s) and `coding` (205 s) are the slow packages.

## Scratch tooling

`/tmp/pigtools/` is gone (the container restarted). `models.bak` — the pristine
`ai/models_generated.go` — went with it; `git show HEAD:ai/models_generated.go` is the same file,
untouched by every phase.

Built for the third pass and worth keeping for the next one (all stdlib-only, all in `/tmp`):

- `/tmp/rmfuncs` — `rmfuncs <file> <name,…>` deletes top-level declarations; `rmfuncs rmimports
  <file>` prunes imports (see the warning above); `rmfuncs extract <file> <name>` prints one
  declaration. Its `extract` path is unreliable for `func` declarations — it drops the `func`
  keyword — so use it for `var`/`const`/`type` only, or restore the file instead.
- `/tmp/rawranges` — go/scanner, prints raw-string line spans; the only dependable way to tell a Go
  import from a JS import inside a string.
- `/tmp/prune.py`, `/tmp/prune2.py` — compiler-driven unused-import pruning (top block only).
- `/tmp/targets.json`, `/tmp/deleted_files.json`, `/tmp/fails.json` — the failure-driven cut lists.