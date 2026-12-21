<!--
SPDX-License-Identifier: MIT
-->

# Source provenance

This file records the source families distributed in the PiG repository. It complements file-level SPDX metadata and [`THIRD_PARTY_NOTICES.md`](../../THIRD_PARTY_NOTICES.md).

## Repository history

The public repository starts from a reviewed clean source root. Earlier private development history is not part of the public Git history. This file records source lineage without publishing private repository names, paths, identities, or workflow evidence.

## Upstream Pi

PiG translates and adapts source from [Pi](https://github.com/earendil-works/pi).

- Upstream pin: `1.9.0` (release tag `v1.9.0`)
- Upstream commit: `1a6ac0bd5f435e21e35f1f9314ac24765664820d`
- Upstream copyright: Copyright (c) 2025 Mario Zechner
- License: MIT
The main translated families are `agent/`, `ai/`, `cmd/`, `coding/`,
`internal/codingagent/`, `tui/`, and parity fixtures derived from observed Pi
behavior. The REUSE annotations retain both upstream and PiG copyright
information for translated families.

The `.upstream/` mirror of the pinned source is deleted; parity oracles are
vendored as `testdata/*.mjs` and `*.golden.json` files beside the tests that
use them.

## Generated provider data

`ai/models_generated.go`, `ai/image_models_generated.go`,
`ai/classifier_models_generated.go` and `ai/providers_generated.go` hold no
rows and list no provider. The generators that produced them (`cmd/gen-models`,
`cmd/gen-classifier-models`, `cmd/check-model-data` and `internal/modelgen`) are
removed, and the files are not regenerable in this tree. Do not repopulate
them: models come from the agent directory's `models.json`, an extension, or a
models store.

## Embedded browser assets

Exported HTML can embed:

- Highlight.js 11.9.0;
- Marked 15.0.4; and
- Markdown-derived material distributed with Marked.

The exact distributed files and license texts are listed in [`NOTICE`](../../NOTICE) and [`THIRD_PARTY_NOTICES.md`](../../THIRD_PARTY_NOTICES.md).

## Other adapted source

PiG ports Pi code that identifies material from:

- OpenTUI;
- `ansi-regex`; and
- `strip-ansi`.

The relevant source files carry SPDX information. The corresponding notices are in [`THIRD_PARTY_NOTICES.md`](../../THIRD_PARTY_NOTICES.md).

## PiG-authored material

PiG-specific extension hosting, Piglet infrastructure, parity tooling, schemas, documentation, and original artwork are licensed under MIT and carry the project copyright declaration through in-file SPDX headers or [`REUSE.toml`](../../REUSE.toml).

## Release validation

Before a release, reviewers reconcile this provenance map with:

- the exact source archive;
- language manifests and lock files;
- generated-file inputs;
- embedded assets;
- license scanner results;
- artifact-specific SPDX SBOMs; and
- the final release archives.

A scanner result does not replace this review.
