# Model catalog generator

Port of Pi's `packages/ai/catalog/**` (the catalog generation model that replaced `packages/ai/scripts/generate-models.ts`).
`go run ./cmd/gen-models` without `-src` fetches the upstream catalogs and writes the built-in model catalog the way Pi's
`node catalog/generate.ts` does, byte for byte:

- `-data-output <dir>`: the provider data files (`<provider>.json`, model values grouped by API) and `.manifest.json` (Pi's
  `src/providers/data`);
- `-json-only -json-output <dir>`: only the public catalog JSON served by pi.dev (`models.json`, `models.all.json`,
  `providers.json`, `providers/<id>.json`, `providers/<id>.all.json`);
- `-strict` fails instead of degrading when upstream data is unexpected, `-data-only` regenerates only the providers already in
  `-data-output`, `-pretty` indents, `-record <dir>` stores every upstream response, `-replay <dir>` serves recorded responses
  instead of fetching;
- `-record-source <dir>` fetches live and, when the run succeeds, replaces the catalog source in `<dir>` (`responses.tar.gz` and
  `meta.json`, the recording the catalogs are made of); `-replay-source <dir>` runs offline over a catalog source and writes the
  manifest `generatedAt` the source's fetch time, so a regeneration writes the same bytes on any day;
- `-merge-source <dir> -merge-ids <provider>/<model>,...` takes the named models from one live models.dev fetch into the catalog
  source in `<dir>` and leaves every other byte of the recording as it is.

`go run ./cmd/gen-models -src <models.generated.ts or .js> -out ai/models_generated.go` is the other job: it turns Pi's generated
catalog into the Go catalogs of package `ai` after a pin bump.

`go run ./cmd/check-model-data -root <upstream ai package root>` validates a hydrated upstream catalog before generation, and
`-hydrate <models.all.json>` hydrates the provider data from a published typed catalog first.

## Adding a provider

One file per provider in `providers/`, registered in `providers/index.go` in the order Pi's `providers/index.ts` uses. A
models.dev provider served on one API, with the compat defaults of that API:

```go
func cerebras() ProviderDefinition {
	return ProviderDefinition{
		ID: "cerebras",
		Models: func(ctx *ProviderContext) ([]ChatModel, error) {
			return ModelsDevModels(ctx, "cerebras", ModelsDevOptions{API: "openai-completions", BaseURL: "https://api.cerebras.ai/v1"})
		},
		Compat: ApiCompatDefaults{"openai-completions": FixedCompat(O("supportsStore", false))},
	}
}
```

`ModelsDevModels` keeps the tool-capable chat models of that models.dev provider and maps names, input modalities, costs
(including context tiers) and limits; `TestReadmeAddingAProviderExample` runs exactly this shape. `ModelsDevOptions` also takes
`Protocol` (keep one API protocol), `SkipDeprecated`, `DefaultContextWindow`/`DefaultMaxTokens` (4096 each when zero), `Include`
and `Map` (return nil from `Map` to skip a model). `Compat` defaults sit under each model's own compat, so model values win.
`Finalize` on the definition overrides both and wins outright.

## Layout

| Path | Pi counterpart | Contents |
| --- | --- | --- |
| `obj.go` | (JavaScript plain objects) | `Obj`, an insertion-ordered plain object: members keep insertion order, spread overwrites in place. The generated JSON is compared byte for byte with Pi's, so models keep the member order Pi's code gives them. |
| `models_dev.go`, `source_openrouter.go`, `source_vercel.go`, `sources.go` | `catalog/sources/` | Upstream fetchers: models.dev v2 (normalized), OpenRouter, Vercel AI Gateway, NVIDIA NIM, Radius. All sources are fetched before anything is built. |
| `providers/<id>.go` | `catalog/providers/<id>.ts` | One file per built-in provider; register new files in `providers/index.go`. |
| `family_*.go` | `catalog/families/<family>.ts` | Facts about a model family that hold on every host. They apply to every provider's models. || `define.go` | `catalog/define.ts` | `ProviderDefinition` and the helpers provider files use. |
| `build.go` | `catalog/build.ts` | Runs the provider definitions in a fixed order. |
| `reasoning.go` | `catalog/reasoning.ts` | models.dev effort values to Pi thinking levels. |
| `modeldata/` | `scripts/model-data.ts`, `hydrate-model-catalog.ts` | Data manifest, structure hash and validation of the data directory. |
| `cmd/gen-models/generate.go` | `catalog/generate.ts` | Flags, staging, validation and output. |

## Build order

For each provider: `Models` returns its chat models (upstream entries mapped to pi models, corrections, authored models;
`ctx.ProviderModels(id)` returns another provider's models from this step); `Compat` defaults for each API sit under each model's
own compat, then the shared rules run (models.dev effort levels for APIs that send them natively, then the family rules); `Finalize`
applies provider-specific behavior per model and wins over the shared rules; `FinalizeAll` runs cross-model logic on the finished
list; image input limits get the default resize profile, then `FinalizeAll` applies. Match the TypeScript object construction exactly
(member order, `||` against `??`, where a spread puts a key): a model that is built differently serializes differently.

## Released clients

Pi (`packages/ai/catalog/README.md`, e675a0d7f): pi.dev serves each published catalog to every released pi at or above
`MINIMUM_PI_VERSION` (`scripts/model-catalog-minimum-version.mjs` in Pi's repository). Released clients use it within hours,
without updating pi, and combine it with their own code's defaults, such as `detectCompat()` in `src/api/openai-completions.ts`
(`DetectCompat` in `ai/openai.go`).

A catalog change must therefore work with the latest release's code, not only with the code in the same commit. Example: a new code
default makes `supportsDeveloperRole: false` redundant for a provider, so the line is removed from the catalog. Released clients still
default to `true` and start sending the `developer` role, which the provider rejects.

If a catalog change needs new code, either keep the catalog working with old code (add explicit values; remove nothing old clients
rely on), or set `MINIMUM_PI_VERSION` to the next release in the same commit. Clients below the minimum keep the last catalog
published for them and receive no further catalog updates. Pi's `npm run check:model-catalog-compat` only catches type errors against
the latest release, not changed behavior.

A released pig is such a client of the catalog its own endpoint serves (`internal/codingagent/remote_catalog_provider.go`, D64): for
each built-in provider it requests `/api/models/providers/<id>` from pi-in-go.dev with the `pig/<version>` user agent (D65), and a
catalog whose `Last-Modified` is later than the bundled data's generation time replaces the bundled models of the same type and id
and adds the others. So the rule above holds for every catalog that endpoint publishes: it must work with the code of the released
pig binaries.

## Checking a change

- `internal/modelgen/providers/evidence_prov*_test.go` runs the registered definitions (`All`) through `BuildCatalog` over
  hand-written upstream data and compares the serialized model fields, member order included, with what the TypeScript
  definitions produce for the same input. Pi has no test for its provider definitions; these are the evidence.
- `internal/modelgen/build_test.go` holds the order rules above: definition order, compat defaults under the model's own compat,
  fresh compat objects per model, family rules before `Finalize`.
- `cmd/gen-models` holds the output rules: the JSON tree, the locale-compare model order, `-pretty`, the model data directory,
  `-data-only`, `-record`/`-replay`.
- `internal/modelgen/modeldata` and `cmd/check-model-data` hold the data manifest, its structure hash and validation.
- `internal/codingagent` `catalog_freshness_test.go` fails when the bundled catalog is older than the `@earendil-works/pi-ai`
  pack pinned in `third_party/pi-packs/manifest.json`.

Comparing against Pi's own generator needs a Pi checkout (`.upstream`); nothing in this repository fetches or compares against
one. Regenerating is `go run ./cmd/gen-models` with a catalog source (`-replay-source`), then `ai/models_generated.go` through
the `-src` form above.