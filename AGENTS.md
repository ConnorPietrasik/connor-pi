# Connor Pi

This is my own fork of PiG, meant to cut out all the stuff I don't care about + maybe add some stuff.
Main things to keep: Base functionality with a local OpenAI-style server, Linux terminal + RPC support.

**Linux only.** No `//go:build` line in the tree names darwin, windows or any BSD, and `GOOS=darwin` / `GOOS=windows` do not build. Don't add a platform fallback, and don't name a file `_unix.go` or `_other.go` expecting a constraint from it: those suffixes are not GOOS values, so the file compiles everywhere. Put the real constraint on the line.

That last rule cuts both ways, and the trap is live in `coding/extension/host/runtimecell`: `readdir_shared_other.go` and `vanished_dir_other.go` carry no build constraint and hold the *only* definitions of `readDirShared` and `windowsDeletion`, so on Linux they are not dead Windows branches but the implementation itself. `ReadDirShared` calls `readDirShared`, and deleting the `_other.go` file breaks the build. The names are misleading; treat them as the real code.

ref/ contains a clone of the inference server that is being targeted. 

## Code and lint policy

Code and interface style:
- Production comments state only current behavior and non-obvious protocol, concurrency, or behavioral invariants. Delete comments that restate code, narrate an implementation pass, or preserve project history.

Go style:
- Use language features available at the module floor. Prefer applicable modern standard-library APIs such as `slices.Sort`, `cmp.Compare`, `maps.Copy`, `slices.Sorted(maps.Keys(m))`, `strings.Cut`, `CutPrefix`, `SplitSeq`, `for i := range n`, `wg.Go`, `min`, and `max`.
- For a sort with a comparison function, `slices.SortFunc` and `slices.SortStableFunc` compile one more copy of the sort (6 to 27 KB) for each element shape. In code that `cmd/pig` links, call `sortx.Func` and `sortx.Stable` from `internal/sortx` instead: they sort up to 12 (`Func`) or 20 (`Stable`) elements as `slices` does, and a longer slice takes 13 to 68% more CPU. Keep `slices.SortFunc` and `slices.SortStableFunc` where n can be large on a timed path (a keystroke, a frame, a listing, a request body) or the element shape is already linked (strings, pointers, ints). Nothing enforces this any more; the perf-lint gate that ratcheted it is gone.
- `go fix -diff ./...` should be empty in the root module and in every maintained nested Go module (`extensions/sdk`, `piglets/pig-bolt`). `make go-fix` runs it in each.
- When observable behavior changes, update the doc comment in the same commit.

## No built-in model catalog

`ai/models_generated.go` holds no rows and `ai/providers_generated.go` lists no provider, so `ListProviders`, `BuiltinProviders` and `BuiltinModels` are empty and every model comes from the agent directory's `models.json`, an extension, or a models store. Do not try to repopulate either file, and the row table is positional (`generatedCatalog` assigns through `generatedMapRef{row, element}`, and `catalog_records.go` and `models_catalog_codec.go` size arrays by `len(generatedRows)`), so removing one row shifts every reference after it. The `GeneratedModel` type, the empty slice and the empty row table are the whole file now.

The catalog toolchain is gone too: `cmd/gen-models`, `cmd/gen-classifier-models`, `cmd/check-model-data` and `internal/modelgen` no longer exist. Neither generator could run here anyway — `gen-models` wanted `.upstream/` and `automation/gen/catalog-source`, and `gen-classifier-models` wanted a published `models.generated.js` — so do not restore them to regenerate a catalog. `ai/classifier_models_generated.go` is empty as well: `GeneratedClassifierModels` is a nil slice with no rows, so the Radius classifier lookup in `ai/radius.go` matches nothing and `GetBuiltinClassifierModels` returns nothing for every provider. A classifier model reaches those accessors only through an extension registration. Do not repopulate it, and do not read a classifier id out of it expecting a row.

Two consequences of that empty catalog are easy to get wrong. **`ProviderStripped` is inert**: it returns `len(models) > 0 && ...` over `registryByProvider`, which `initRegistryProvider` builds solely from `GeneratedModels`, so it is false for every provider and its `api_key_providers.go` and `provider_strip.go` guards never fire. What actually hides a model is the API-level strip, `pigstrip.Has(pigstrip.ListAPIs, api)`, asked by `strippedAPIError` and `strippedDirectAPIError`. Do not reason about visibility from `ProviderStripped`, and do not "fix" it by populating the catalog.

The API-level strip hides a model from discovery but does **not** refuse it everywhere: a provider declared in `models.json` with a stripped `api` is omitted by `--list-models`, yet `BuildModel` plus `ModelRuntime().StreamSimple` still builds and streams it. `coding/codex_stream_upstream_test.go` asserts a successful stream for `openai-codex-responses` against a test server. So a stripped API is undiscoverable, not unreachable, and `openai-codex` remaining a login target is not dead code even though its API is stripped. Check both surfaces before calling either one junk.

The local server does not depend on any of it. `ai/compat.go` registers `openai-completions` from its own `builtinAPIs` table, and `getOpenAICompletionsCompat` resolves compat from the provider id and base URL, never from the catalog. What a provider absent from the catalog gets is `ProviderDisplayName` falling back to the id and `ProviderBaseURL` to "", so `builtinProviderNames` and `builtinProviderBaseURLs` are empty too.

Three tables keyed by provider id are *not* dead and must stay: `builtinClassifiers`, `builtinFilterAllModels` and `builtinStreamWrappers`. `internal/codingagent/model_typed_provider.go` builds a `ModelsProvider` for a native or extension provider and asks them for its classifiers and filters, and `WrapBuiltinProvider` applies the stream-wrapper table per model.

The catalog's fixture casualties are fixed: `ai` and `coding` both pass with an empty catalog (`ai` ~90 s, `coding` ~55-65 s warm). Nothing reads a model id out of `GeneratedModels` any more. Do not re-add such a lookup; a model in a test comes from a fixture, an extension or `models.json`.

## Hard-won rules

- **Do not run `go work sync`.** It rewrites `extensions/sdk/go.mod` and `piglets/pig-bolt/go.mod` from `go 1.26` to `go 1.26.0`, after which `coding/extension/host/subprocess/testdata/sdk-fixture` (pinned at `go 1.26`) fails with "updates to go.mod needed", taking down 30-odd `coding/cli` tests. `git checkout HEAD -- extensions/sdk/go.mod piglets/pig-bolt/go.mod` restores it. `go mod tidy` alone is safe, but not a no-op after a cut: deleting the last importer of a module leaves its `require` behind, so run it after removing code and check the diff.
- `go vet ./...` does not compile tagged tests. `make vet-stripped` runs `go vet` with every `pig_strip_*` tag the tree declares at once, which is the only thing that proves those paths still compile. Run both.
- `go build` does not compile tests at all, and `go vet` stops at 10 errors per package. To enumerate every break a cut made across the test tree, use `go test -c -gcflags=-e -o /dev/null ./pkg/`.
- Work compiler-driven, then run the tests. A cut that compiles can still have dropped a case: a table row or a `Compat:` assertion disappears with the file it lived in and nothing reports it. Compiler-driven editing lost the Mistral case in `coding/model.go` and a `Compat:` assertion in a Gemini test the same way, both while green.
- A guard in one entry point does not cover an exported wrapper around the same helper. `streamSimpleAs` rejects a stripped API before it resolves anything, but `ApplyOmittedReasoning` calls `applyOmittedReasoningFor` with no such check, so a branch that looks dead behind one guard is not dead. Check every caller of the helper, not just the guarded one.
- Deleting a provider or an API leaves three kinds of residue that the compiler cannot see. Enumerate them by hand: census rows (`marshaler_census_test.go`, `unmarshaler_census_test.go` fail at runtime naming the row to remove), map and table entries keyed by the dead id (`hookedProviders`, `providerCatalogCases`, the auth display and env-key tables), and catalog accessors whose only caller is a completeness test.
- Bulk regex line-deletion corrupts Go. Multi-line composite literals, `case` bodies and `if/else` branches break when a line holding a dead symbol is deleted on its own. Recover with `git checkout HEAD -- <file>` and redo the edit with **brace matching** from the enclosing `{`, `case` or `t.Run(` — never by line. This also bites `sed`: `&` in a replacement expands to the whole match, so a pattern or replacement containing `&&` silently mangles the file.
- `ai/zz_upstream_helpers_test.go` is `package ai` and can't import `github.com/Pi-in-Go/PiG/ai` or it causes an import cycle.

## SDK bundles

`internal/gosdkbundle/sdk.zst` embeds the Go extension SDK so an out-of-tree Go build finds one matching the running binary; `coding/extension/pigsdk` stages it. Startup stages it (`stageExtensionSDKsFor`); `pig reload`, `pig extension init`, `pig extension upgrade`, `pig package`, the login preview and `pig diagnose` read the staged copy. What needs the Go SDK specifically is a Go extension build: `pig_strip_extension_sdk_go` compiles the bundle out, `pig extension init <path>` then reports the strip, and Node/TS extensions are unaffected.

After editing any file of `extensions/sdk`, run **`make sdk-bundles`**. `TestBundledFilesCoverTheModule` catches a file added or removed and never packed, and `TestTheFrameHoldsTheModuleFilesText` catches an edited file whose new text is not in the frame; the hash test only proves the frame agrees with itself, so without the latter an edit ships stale SDK text silently.

## Docs bundle

`internal/pigdocs/content/*.md` is **not** what ships. `pigdocs.go` does `//go:embed pages.zst`, a single pre-packed frame of every page, and `pages_gen.go` holds `pageNames`, `pageSizes` and the `contentDigest`. Editing a `.md` file changes nothing users see until the frame is repacked, and **no test compares the frame to `content/`** — `go test ./internal/pigdocs/` stays green on a stale frame, so a doc edit ships stale text silently. This is the SDK-bundle trap again with the guard missing.

Repack with `go run ./tmp/docrepac -write`; verify with `go run ./tmp/docrepac` (no flag), which exits 2 on the first page whose frame bytes differ from its file and 3 when `contentDigest` disagrees. The bundle directory is named from the digest (`bundle-<16 hex>`), so a successful repack changes it.

Two things about that tool: the commands `pigdocs_test.go`'s `regenerate` constant advertises — `go generate ./internal/pigdocs` and `make docs-bundle` — **do not exist**; there is no `go:generate` directive and no `docs-bundle` target. The generator it names, `automation/gen/pack-pigdocs.go`, is gone too; `automation/gen/` holds only `packsdk`. And `tmp/` is what `make clean` deletes, so `tmp/docrepac` is the only way to repack and `make clean` destroys it. Move it out of `tmp/` or expect to lose it.

`docrepac` rewrites page contents in place and keeps `pageNames` as it finds them, so it cannot add or remove a page: a new or deleted `content/*.md` needs a hand-edited `pageNames` and `pageSizes`.

## Environmental failures

Only `/dockerx` survives a container restart; `$HOME`, `/tmp` and their caches do not.

`.upstream/` is deleted, but most `*_upstream_test.go` files still pass: their oracle is a vendored `testdata/*.mjs`, not the upstream tree, and `internal/pioracle`, the machinery that printed `Pi oracle: <err>`, is gone. The two tests that read the tree itself skip while it is absent: `TestDynamicToolsModeBindingReachesProvider` in `coding/cli/dynamic_tools_test.go`, and `examples/extensions/plan-mode`'s upstream test (a nested module).

Also missing or wrong, depending on the container: `extensions/sdk-ts/node_modules/@earendil-works/pi-coding-agent`, `sbcl`, `Xvfb`, `xkbcomp`, and Node v26.13.1 against the pinned v24.22.2.

**`.pig-tools/env.sh`** puts the pinned zstd, tmux and the dev tools on `PATH` and sets `PIG_CACHE_HOME` and `PIG_ZSTD`; source it once per container. Without them `go generate` and the terminal tests fail. The directory is durable, but the script that wrote it (`automation/dev/local-test-tools.sh`) is gone, so it is hand-maintained: nothing regenerates it, and deleting it loses the toolchain.

The startup allocation budgets in `coding/cli/startup_alloc_budget_test.go` gate `pig --version` and a warm first prompt, both with wide headroom. The per-directory-level budget that used to sit beside them is gone: it measured the difference of two whole-process totals divided by 32, and its byte ceiling (2600, calibrated on another host against a much larger tree) failed here at about 4100-4190 from `13835290d` on, while its object bar passed and every absolute budget passed. Do not reinstate it without measuring the ceiling on this host.

This container has no reaping init: PID 1 is `pi`, so killed grandchildren stay zombies and `syscall.Kill(pid, 0)` keeps succeeding on them. `go test ./...` does not reach `piglets/pig-bolt` anyway, because the root pattern covers neither `extensions/sdk` nor `piglets/pig-bolt`; test both nested modules separately. `TestTrainRunTimeoutEndsTheProcessesTheRunStarted` in `piglets/pig-bolt/extensions/boltruntime` used to fail on the zombie problem alone but passes now (0.5 s), so treat a failure there as real, not environmental.

Four more fail only when `go test ./...` runs every package at once, and pass every time in isolation, so re-run a package before believing them: `TestExecCommandReportsTheSignalOfACommandKilledByAnother/HUP` in `coding/extension` (the `sh -c "kill -s HUP $$"` child exits 0 instead of taking the signal), `TestSignedPigletBinaryRefusesAlteration/stripped` in `coding/pigletbuild` (`fork/exec ...: text file busy`), `TestInspectContextFooterRendersTheBuiltInFooter` in `internal/evals/evalsuites` (needs tmux on `PATH`, so source `.pig-tools/env.sh` in the same shell that runs `make test`), and `TestUnescapeForStringifyCopiesSpans` in `internal/jsstring` (a *relative* timing gate wanting `UnescapeForStringify` at least 2x faster than a byte loop, which 16-way load collapses). `make test` in a shell that never sourced the toolchain fails on the tmux one alone.

Slow on a warm cache: `coding/cli` (791 s), `coding/extension/host/subprocess` (255 s), `internal/codingagent` (177 s), `tui` (170 s), `ai` (85 s), `coding` (70 s). `go test`'s 10-minute default package timeout is too short for `coding/cli`; `make test` raises it to 30 minutes.
