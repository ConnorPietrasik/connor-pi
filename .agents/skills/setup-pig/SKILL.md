---
name: setup-pig
description: Check and prepare only the tools needed for a selected PiG task.
---

<!--
SPDX-License-Identifier: MIT
-->

# Set up PiG development

Connor Pi is Linux-only. Start by identifying one task:

1. run an existing PiG binary;
2. build PiG from source;
3. author a Go extension;
4. build a Piglet Binary; or
5. run the test suite.

If the user did not select a task, ask which task they need. Do not install
the complete toolchain by default.

Read `go.mod` before checking versions. Repository files are the version
authority: the root module pins `toolchain go1.27.4`, and the Go extension
SDK module (`extensions/sdk/go.mod`) and `piglets/standard/go.mod` set a
`go 1.26` floor.

## Inspect the host

Check the operating system and only the commands required for the selected
task. Use non-mutating commands such as:

```bash
uname -srm
go version
git --version
tmux -V
```

Source `.pig-tools/env.sh` once per container before running tests: it puts
the pinned `zstd` and `tmux` on `PATH` and sets `PIG_CACHE_HOME` and
`PIG_ZSTD`. Without it, terminal tests fail on missing `tmux`.

Report installed, missing, and incompatible tools separately.

## Requirements by task

| Task | Required tools |
|---|---|
| Run an existing binary | a compatible PiG binary |
| Build PiG | Git and the Go toolchain named by the `toolchain` line of `go.mod` |
| Author a Go extension | a PiG binary and Go 1.26 or newer |
| Build a Piglet Binary | Go |
| Run the test suite | Go, Git, and `tmux` on `PATH` (see above) |

Models come from the agent directory's `models.json`, an extension, or a
models store; there is no built-in provider catalog. The local OpenAI-style
server is reached through an `openai-completions` provider in `models.json`.

## Installation boundary

Before installing or replacing a tool:

1. show the missing tool and required version;
2. check for an existing manager such as `mise`, `asdf`, or the host
   package manager;
3. propose one command appropriate for the host; and
4. ask the user for approval.

Do not use `sudo`, modify global Git configuration, replace a system
toolchain, or pipe a downloaded script into a shell without explicit
approval.

## Verify the selected task

Use the smallest maintained command:

```bash
make build
```

For a binary, use:

```bash
make pig
./bin/pig version
```

For extension authoring, use:

```bash
pig extension init <directory>
```

For the full suite, use:

```bash
make test   # go test -timeout 30m ./...
make vet    # go vet ./... plus every pig_strip_* tag together
```

Report every command run, its result, and any tool that still requires user
approval.