# Connor Pi

This is my own fork of PiG, meant to cut out all the stuff I don't care about + maybe add some stuff.
Main things to keep: Base functionality with a local OpenAI-style server. RPC support.

**Linux only.** No `//go:build` line in the tree names darwin, windows or any BSD, and `GOOS=darwin` / `GOOS=windows` do not build. Don't add a platform fallback, and don't name a file `_unix.go` or `_other.go` expecting a constraint from it: those suffixes are not GOOS values, so the file compiles everywhere. Put the real constraint on the line.

## Code and lint policy

Code and interface style:
- Production comments state only current behavior and non-obvious protocol, concurrency, or behavioral invariants. Delete comments that restate code, narrate an implementation pass, or preserve project history.

Go style:
- Use language features available at the module floor. Prefer applicable modern standard-library APIs such as `slices.Sort`, `cmp.Compare`, `maps.Copy`, `slices.Sorted(maps.Keys(m))`, `strings.Cut`, `CutPrefix`, `SplitSeq`, `for i := range n`, `wg.Go`, `min`, and `max`.
- For a sort with a comparison function, `slices.SortFunc` and `slices.SortStableFunc` compile one more copy of the sort (6 to 27 KB) for each element shape. In code that `cmd/pig` links, call `sortx.Func` and `sortx.Stable` from `internal/sortx` instead: they sort up to 12 (`Func`) or 20 (`Stable`) elements as `slices` does, and a longer slice takes 13 to 68% more CPU. Keep `slices.SortFunc` and `slices.SortStableFunc` where n can be large on a timed path (a keystroke, a frame, a listing, a request body) or the element shape is already linked (strings, pointers, ints). Nothing enforces this any more; the perf-lint gate that ratcheted it is gone.
- `go fix -diff ./...` should be empty in the root module and in every maintained nested Go module (`extensions/sdk`, `piglets/pig-bolt`). `make go-fix` runs it in each.
- When observable behavior changes, update the doc comment in the same commit.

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

## Environmental failures

Only `/dockerx` survives a container restart; `$HOME`, `/tmp` and their caches do not.

`.upstream/` is deleted, but most `*_upstream_test.go` files still pass: their oracle is a vendored `testdata/*.mjs`, not the upstream tree, and `internal/pioracle`, the machinery that printed `Pi oracle: <err>`, is gone. The two tests that read the tree itself skip while it is absent: `TestDynamicToolsModeBindingReachesProvider` in `coding/cli/dynamic_tools_test.go`, and `examples/extensions/plan-mode`'s upstream test (a nested module).

Also missing or wrong, depending on the container: `extensions/sdk-ts/node_modules/@earendil-works/pi-coding-agent`, `sbcl`, `Xvfb`, `xkbcomp`, and Node v26.13.1 against the pinned v24.22.2.

**`.pig-tools/env.sh`** puts the pinned zstd, tmux and the dev tools on `PATH` and sets `PIG_CACHE_HOME` and `PIG_ZSTD`; source it once per container. Without them `go generate` and the terminal tests fail. The directory is durable, but the script that wrote it (`automation/dev/local-test-tools.sh`) is gone, so it is hand-maintained: nothing regenerates it, and deleting it loses the toolchain.

`TestStartupAllocationPerDirectoryLevel` in `coding/cli` fails on a clean checkout here: 4100-4154 bytes per directory level against a ceiling of 2600 calibrated on another machine, 13 objects against a ceiling of 15. The host's, not the tree's.

Two more fail only when `go test ./...` runs every package at once, and pass every time in isolation, so re-run a package before believing them: `TestExecCommandReportsTheSignalOfACommandKilledByAnother/HUP` in `coding/extension` (the `sh -c "kill -s HUP $$"` child exits 0 instead of taking the signal) and `TestSignedPigletBinaryRefusesAlteration/stripped` in `coding/pigletbuild` (`fork/exec ...: text file busy`).

Slow on a warm cache: `coding/cli` (791 s), `coding/extension/host/subprocess` (255 s), `internal/codingagent` (177 s), `tui` (170 s), `ai` (85 s), `coding` (70 s). `go test`'s 10-minute default package timeout is too short for `coding/cli`; `make test` raises it to 30 minutes.