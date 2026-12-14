# Handoff: Windows + PowerShell cut

Last state: **both cuts are applied and uncommitted** in `/dockerx` on `master` (HEAD `1e05c3a69`).
`git status` shows ~616 files changed, **548 insertions, 27,106 deletions**. Nothing is committed.

Two changes are in the working tree, not in separate commits:

1. **Windows support removed** (previous session)
2. **PowerShell tool removed** (this session) — this is the one with loose ends

---

## Start here tomorrow

### 1. Fix the one known-broken test (the only confirmed regression left)

`internal/codingagent/extension_host_info_test.go` — two tests fail. The fixture lists still name the
retired tool:

```
extension_host_info_test.go:52: no filters: getAllTools names = [read bash edit write grep find ls two one],
    want [read bash powershell edit write grep find ls two one]
extension_host_info_test.go:164: builtin "powershell" missing OutputSchema in getAllTools
```

Lines to fix: 46, 49 (drop `"powershell"` from the expected lists), 144 (comment), 162 (the loop
`[]string{"read", "bash", "powershell"}`).

### 2. Then finish the test-file sweep

`go vet ./...` is clean, so these all **compile** — they are latent, not build breaks. Grep and clean:

```bash
grep -rn -i 'powershell\|pwsh' --include='*.go' . \
  | grep -v node_modules | grep -v 'runtime-node/shims'
```

Files still carrying references, and what I believe each is:

| File | Note |
|---|---|
| `internal/codingagent/extension_host_info_test.go` | **confirmed failing — fix first** |
| `coding/cli/rpc_tool_flags_test.go` | 6 hits; `"powershell"` in `all:` fixture lists (lines 48-67). Unverified — the `coding/cli` suite times out at 600 s, so it never got checked. |
| `test/docs-drift/samples_test.go:54` | `"powershell": nil` map entry |
| `internal/codingagent/clipboard*.go` + tests | **leave alone** — `powershell.exe` under WSL, runs on Linux (see "Judgment calls") |
| `internal/codingagent/tool_render_shell_test.go` | prompt strings / comments |
| `internal/codingagent/builtin_tools_scoping_test.go` | comments |
| `coding/extension/host/subprocess/runtime_node_view_test.go` | **leave alone** — tests the *vendored* TS SDK (`pi-dist`), which still has PowerShell upstream |
| `coding/extension/host/subprocess/node_cell_process_snapshot_test.go` | unverified |
| `internal/codingagent/{tools,durable}/*_test.go`, `coding/tool_definitions*_test.go`, `automation/ci/preflight/rules_spdx_test.go` | mostly comments / SPDX lists |
| `tui/highlight.go`, `extensions/sdk/language.go` | **leave alone** — `"ps1": "powershell"` is a syntax-highlighting language name, not the tool |

### 3. Re-run the full test sweep (this is what ran out of time)

The wide sweep was started three times and **aborted twice on timeout**. It never completed, so the
tree is verified green on build/vet but **not fully verified on tests**. Run it with a generous
timeout, ideally overnight:

```bash
cd /dockerx && go test ./internal/... ./coding/... ./durable/... ./chord/... ./mcp/... ./ai/... ./tui/... ./bench/... \
  2>&1 | grep -E '^(FAIL|--- FAIL)' | sed 's/ ([0-9.]*s)//' | sort -u > /tmp/ps_final.txt
```

Note `coding/cli` takes ~600 s and **times out at baseline too** — that `FAIL` is expected.

---

## Do not chase these: pre-existing at HEAD

Confirmed identical on a clean `HEAD` worktree (`.upstream/` deleted, plus missing tools):

- `coding/extension/host/subprocess` — ~30 tests needing `PIG_SDK_RS_ROOT` / `PIG_SDK_PY_ROOT`
- `internal/evals/evalsuites` — `tmux` not installed
- `mcp` — `TestStdioTransportKillsAServerThatIgnoresShutdownIncludingItsChildren`
- `bench/evals` `test_memory_peak_sees_an_allocation`
- `automation/release` `test_workflow_attaches_evidence_without_changing_scan_policy` (needs `.github/`, already cut)
- `internal/codingagent` `TestUpstreamVersionReadsPigversion`-style: `pigversion.go` has no `UpstreamPackageVersion` const

Baseline reference lists are saved at `/tmp/wide_base.txt` (HEAD) and `/tmp/base_names.txt`.

---

## Verified clean (as of the wrap-up)

- `gofmt -l .` → 0 files
- `go build ./...` → clean
- `go vet ./...` → clean (ignoring the vendored `third_party/sqlite` `unsafe.Pointer` noise)
- `go vet -tags live ./ai/ ./coding/` → clean
- `GOOS/GOARCH` build OK: linux/amd64, linux/arm64, darwin/amd64, darwin/arm64
- `GOOS=windows` **fails to build** — expected, that's the point
- `automation/ci` Python suite: **250/250 pass**
- `automation/release`: 11/12 (1 pre-existing above)
- `bench/evals`: 146/147 (1 pre-existing above)

Method that worked well: `git worktree add /tmp/base HEAD` and diff the failing-test sets. Reuse it.

---

## Judgment calls I made — review these

I cut the *tool* but deliberately left three things that only look related:

1. **WSL clipboard path** (`internal/codingagent/clipboard.go`, `clipboard_copy.go`) shells out to
   `powershell.exe` *from a Linux host under WSL* to read the Windows clipboard. This is live behavior
   on Linux, not Windows support. Kept.
2. **`.ps1` → `powershell` syntax highlighting** (`tui/highlight.go`, `extensions/sdk/language.go`).
   A `.ps1` file should still highlight as PowerShell. Kept.
3. **Vendored TS SDK** (`coding/extension/host/subprocess/runtime-node/shims/pi-dist/`) still contains
   upstream Pi's `powershell` tool and `docs/windows.md`. Untouched — it's a pinned vendor copy.

Also kept from the Windows round, still worth your call:

- **WSL detection** (`git_watcher.go`, `selfupdate_tier.go`, `keybindings`) — runs on Linux hosts
- **`third_party/jsonschema`** — 2 `runtime.GOOS == "windows"` sites; `FORK.md` claims "copied unchanged"
- **Windows path handling in shared code** — `nodeurl`, `minimatch`, `packagecontent` drive/UNC logic,
  and `resolvepath`'s `OverridePlatform` test seam (kept so case-folding still runs on any host)
- **macOS/BSD** — entirely untouched, as asked

---

## Public API removed (breaking)

Worth a CHANGELOG entry and a thought about whether anything external depends on it:

- `tools`: `PowerShellTool`, `CreatePowerShellTool`, `PowerShellToolOptions`, `ToolsOptions.Powershell`,
  `PowerShell{SpawnContext,SpawnHook,Operations}`, `NewLocalPowerShellOperations`, `GetPowerShellConfig`
- `tools.BuiltinToolActive` / `SelectBuiltinTools` **lost their `allowed` parameter** — the opt-in
  built-in mechanism existed only for PowerShell. `AllowedTools` itself is untouched.
- `extension`: `PowerShellToolResultEvent`, `PowerShellToolDetails`, `PowerShellToolInput`,
  `IsPowerShellToolResult`
- `coding`: `CreatePowerShellToolDefinition`
- `durable/tools`: `CreatePowerShellTool`, `PowerShellToolInput`, `PowerShellToolOptions`
- `extensions/sdk` (separate module): `CreatePowerShellTool`, `CreatePowerShellToolDefinition`,
  `CreateLocalPowerShellOperations`, `IsPowerShellToolResult`, `ToolsOptions.Powershell`

---

## Things that are generated — regenerate, don't hand-edit

```bash
make piglet-strip-ids   # internal/pigstrip/ids_generated.go AND coding/piglet/piglet.schema.json strip enums
```

Gotcha found the hard way: `coding/piglet/piglet.schema.json` has **two** tool enums. The `stripToolId`
one is generated; the `tools` one near line 45 is **hand-authored** and had to be edited by hand.

`coding/testdata/pi_tool_definitions.json` is an upstream Pi capture and still contains `PowerShell`.
I did not edit the file — `coding/tool_definitions_pi_wire_test.go` now does `delete(golden, "PowerShell")`
with a comment. Change that approach if you'd rather the capture stay pristine another way.

---

## Files worth knowing

- `changelog.d/cut-windows-support-7c1a4e9d2f.md` — changelog fragment for the Windows round.
  **No fragment written yet for the PowerShell round** — add one.
- `README.md`, `docs/site/docs/` — Windows round cleaned these; the docs still describe the `powershell`
  tool (`docs/cli.md:149`, `docs/how-pig-works.md:65`, `docs/shell-aliases.md:14`, `docs/usage.md`) and
  **have not been updated for the PowerShell removal**.
- `automation/release/npm/` — Windows packaging removed, 5 platform packages now.
