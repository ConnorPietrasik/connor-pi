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

- **Do not run `go work sync`.** It rewrites `extensions/sdk/go.mod` and `piglets/pig-bolt/go.mod` from `go 1.26` to `go 1.26.0`, after which `coding/extension/host/subprocess/testdata/sdk-fixture` (pinned at `go 1.26`) fails with "updates to go.mod needed", taking down 30-odd `coding/cli` tests. `git checkout HEAD -- extensions/sdk/go.mod piglets/pig-bolt/go.mod` restores it. `go mod tidy` alone is safe: on a clean tree it is a no-op and exits 0.
- `go vet ./...` does not compile tagged tests. `make vet-stripped` runs `go vet` with every `pig_strip_*` tag the tree declares at once, which is the only thing that proves those paths still compile. Run both.
- Work compiler-driven, then run the tests. Compiler-driven editing is what lost the Mistral case in `coding/model.go` and `Compat:` in `google_prefixed_ids_test.go`: both compiled.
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

Slow on a warm cache: `coding/cli` (791 s), `coding/extension/host/subprocess` (255 s), `internal/codingagent` (177 s), `tui` (170 s), `ai` (109 s), `coding` (89 s). `go test`'s 10-minute default package timeout is too short for `coding/cli`; `make test` raises it to 30 minutes.