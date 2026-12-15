# Connor Pi

This is my own fork of PiG, meant to cut out all the stuff I don't care about + maybe add some stuff.
Main things to keep: Base functionality with a local OpenAI-style server. RPC support.

## Code and lint policy

Code and interface style:
- Production comments state only current behavior and non-obvious protocol, concurrency, or behavioral invariants. Delete comments that restate code, narrate an implementation pass, or preserve project history.

Go style:
- Use language features available at the module floor. Prefer applicable modern standard-library APIs such as `slices.Sort`, `cmp.Compare`, `maps.Copy`, `slices.Sorted(maps.Keys(m))`, `strings.Cut`, `CutPrefix`, `SplitSeq`, `for i := range n`, `wg.Go`, `min`, and `max`. For a sort with a comparison function, `slices.SortFunc` and `slices.SortStableFunc` compile one more copy of the sort (6 to 27 KB) for each element shape. In code that `cmd/pig` links, call `sortx.Func` and `sortx.Stable` from `internal/sortx` instead: they sort up to 12 (`Func`) or 20 (`Stable`) elements as `slices` does, and a longer slice takes 13 to 68% more CPU. Keep `slices.SortFunc` and `slices.SortStableFunc` where n can be large on a timed path (a keystroke, a frame, a listing, a request body) or the element shape is already linked (strings, pointers, ints), and give the reason in the `sort-instance` entry of `automation/ci/perflint/baseline.toml`: `make perf-lint` fails on a new use without one.
- `go fix -diff ./...` should be empty in the root module and in every maintained nested Go module (`make go-fix-clean` runs it in each).
- When observable behavior changes, update the doc comment in the same commit.

## Hard-won rules

- `go mod tidy` and `go work sync` are safe on this tree. The old "never run them" rule protected a `cloud.google.com/go/compute` pin that `go mod tidy` dropped, which left `golang.org/x/oauth2/google`'s import ambiguous against the version viper selects; that pin went with the cloud cut, and the comment in `go.mod` explaining it went too. Both commands now exit 0 and leave the build, vet and tests passing.
- `go vet ./...` does not compile tagged tests. `make vet` loops every build tag the tree declares, read from `automation/ci/vet-tags.txt` by `automation/ci/vet-tags.sh`. That file is a gate, not a note: `vet-tags.sh check` fails on a tag a `//go:build` line names with no row, and on a row no Go file names, so deleting the last file of a tag means deleting its row in the same commit.
- Work compiler-driven, then run the tests. Compiler-driven editing is what lost the Mistral case in `coding/model.go` and `Compat:` in `google_prefixed_ids_test.go`: both compiled.
- Bulk regex line-deletion corrupts Go. Multi-line composite literals, `case` bodies and `if/else` branches break when a line holding a dead symbol is deleted on its own. Recover with `git checkout HEAD -- <file>` and redo the edit with **brace matching** from the enclosing `{`, `case` or `t.Run(` — never by line.
- `ai/zz_upstream_helpers_test.go` is `package ai` and can't import `github.com/Pi-in-Go/PiG/ai` or it causes an import cycle.

## Environmental failures

Only `/dockerx` survives a container restart; `$HOME`, `/tmp` and their caches do not.

`.upstream/` is deleted, but most `*_upstream_test.go` files still pass: their oracle is a vendored `testdata/*.mjs`, not the upstream tree, and `internal/pioracle`, the machinery that printed `Pi oracle: <err>`, is gone. The two tests that read the tree itself skip while it is absent: `TestDynamicToolsModeBindingReachesProvider` in `coding/cli/dynamic_tools_test.go`, and `examples/extensions/plan-mode`'s upstream test (a nested module).

Also missing or wrong, depending on the container: `extensions/sdk-ts/node_modules/@earendil-works/pi-coding-agent`, `sbcl`, `Xvfb`, and Node v26.13.1 against the pinned v24.22.2.

**`make local-tools`** builds tmux and the pinned zstd into `.pig-tools/` (gitignored, so durable) and writes `.pig-tools/env.sh`; source it once per container for `PATH`, `PIG_CACHE_HOME` and `PIG_ZSTD`. Without them `go generate` and the terminal tests fail. `--check` reports.

Two gates cannot run here. `make perf-lint` fails to load `internal/atomicfile` under `GOOS=windows`, which perflint loads as well: `links_other.go` carries no build constraint, so `syscall.Stat_t` is undefined there. The `sort-instance` ratchet above is therefore not enforced on this host. `automation/ci/race-coverage.sh` reads `.github/workflows/nightly.yml`, which is deleted.

`TestStartupAllocationPerDirectoryLevel` in `coding/cli` fails on a clean checkout here: 4050-4170 bytes per directory level against a ceiling calibrated on another machine, objects as predicted. The host's, not the tree's.

`internal/testenv`, `test/perfgate` (263 s), `coding/cli` (1036 s), and `coding` (205 s) are slow.

## pig-xvfb

**`pig-xvfb`** exists because `Xvfb` executes `xkbcomp` via `/usr/bin/xkbcomp` absolute path which no unprivileged install can write to. It execs the command in a private mount namespace (`unshare -r --map-root-user --mount`) that has a copy of system `/usr/bin` plus `Xvfb` and `xkbcomp` in the prefix. Only run display tests in it — the caller uid maps to root inside, so a test that reads the uid may get a different answer than on the host.
