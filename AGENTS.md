# Connor Pi

This is my own fork of PiG, meant to cut out all the stuff I don't care about + maybe add some stuff.

## Code and lint policy

Code and interface style:
- Production comments state only current behavior and non-obvious protocol, concurrency, or behavioral invariants. Delete comments that restate code, narrate an implementation pass, or preserve project history.

Go style:
- Use language features available at the module floor. Prefer applicable modern standard-library APIs such as `slices.Sort`, `cmp.Compare`, `maps.Copy`, `slices.Sorted(maps.Keys(m))`, `strings.Cut`, `CutPrefix`, `SplitSeq`, `for i := range n`, `wg.Go`, `min`, and `max`. For a sort with a comparison function, `slices.SortFunc` and `slices.SortStableFunc` compile one more copy of the sort (6 to 27 KB) for each element shape. In code that `cmd/pig` links, call `sortx.Func` and `sortx.Stable` from `internal/sortx` instead: they sort up to 12 (`Func`) or 20 (`Stable`) elements as `slices` does, and a longer slice takes 13 to 68% more CPU. Keep `slices.SortFunc` and `slices.SortStableFunc` where n can be large on a timed path (a keystroke, a frame, a listing, a request body) or the element shape is already linked (strings, pointers, ints), and give the reason in the `sort-instance` entry of `automation/ci/perflint/baseline.toml`: `make perf-lint` fails on a new use without one.
- `go fix -diff ./...` should be empty in the root module and in every maintained nested Go module (`make go-fix-clean` runs it in each).
- When observable behavior changes, update the doc comment in the same commit.

## Hard-won rules

- **Never run `go mod tidy` or `go work sync`**: `go.mod` carries a comment explaining why. The pin is for a dependency nothing links but the build still needs.
- `go vet ./...` does not compile tagged tests. Loop through these as well: `go vet -tags live ./ai/ ./coding/` and `go vet -tags integration ./test/integration/`
- Work compiler-driven, then run the tests. Compiler-driven editing is what lost the Mistral case in `coding/model.go` and `Compat:` in `google_prefixed_ids_test.go`: both compiled.
- Bulk regex line-deletion corrupts Go. Multi-line composite literals, `case` bodies and `if/else` branches break when a line holding a dead symbol is deleted on its own. Recover with `git checkout HEAD -- <file>` and redo the edit with **brace matching** from the enclosing `{`, `case` or `t.Run(` — never by line.
- `ai/zz_upstream_helpers_test.go` is `package ai` and can't import `github.com/Pi-in-Go/PiG/ai` or it causes an import cycle.

## Environmental failures

`.upstream/` was deleted so every oracle test will fail when run. (`Pi oracle: exit status 1` / `node: exit status 1` / `no such file or directory <path to .upstream/...>`)

Also missing or wrong, depending on the container: `extensions/sdk-ts/node_modules/@earendil-works/pi-coding-agent`, `sbcl`, `tmux`, `Xvfb`, a `zstd` binary, and Node v26.13.1 against the pinned v24.22.2.

`internal/testenv`, `test/perfgate` (263 s), `coding/cli` (1036 s), and `coding` (205 s) are slow.

## pig-xvfb

**`pig-xvfb`** exists because `Xvfb` executes `xkbcomp` via `/usr/bin/xkbcomp` absolute path which no unprivileged install can write to. It execs the command in a private mount namespace (`unshare -r --map-root-user --mount`) that has a copy of system `/usr/bin` plus `Xvfb` and `xkbcomp` in the prefix. Only run display tests in it — the caller uid maps to root inside, so a test that reads the uid may get a different answer than on the host.

## Generated files

- `docs/site/docs/` is the source of the shared documentation pages; `internal/pigdocs/content/` is generated *from* it (`automation/gen/gen-docs-bundle.py`). Edit the site page. (`providers.md` is in `deferred_pairs` in `internal/pigdocs/bundle-manifest.json`, so its bundle copy is hand-written and doesn't match the site page.)
- The following cannot be regenerated in a container (pinned oracle `extensions/sdk-ts/node_modules` and `automation/pin/frozen/` missing): `ai/*_generated.go`, `extensions/sdk-ts/pi-pin.d.ts`, the vendored `shims/pi-dist/**` tree and its `shims/pi-dist/pi-ai/sdk-bundle/`. Hand-editing the generated Go files is this fork's established practice; the vendored JS tree isn't because the extension runtime loads the sdk bundle so to cut a module in there you have to regenerate the whole tree and bundle.
- `ai/provider_names.go`'s `builtinProviderNames` map holds exactly the 39 keys of `ai.GeneratedProviders`, no more and no fewer.
