# Providers

This page describes how PiG resolves providers and credentials. PiG talks to inference providers via a provider registry it shares with the Pi compatibility model.

PiG supports the `openai-completions`, `openai-responses` and `pi-messages` wire APIs. `anthropic-messages`, `google-generative-ai`, `google-interactions`, `mistral-conversations` and `openai-codex-responses` are stripped, so their models are offered nowhere (`--list-models`, `/model`, the `--models` scope, the startup default, RPC and the extension model registry), their provider is not a login provider and building one reports the strip instead of reaching a network. Note: `openai-codex` is still offered as a login target, but the OpenAI Codex Responses API is stripped. This means that this build does not support Anthropic, Google Gemini or Mistral models.

## Where providers come from

PiG registers no built-in providers and no built-in models in this build. You must declare models in `~/.pig/agent/models.json`, or register them with a provider extension, or with the Radius gateway flow which writes to `~/.pig/agent/models-store.json`. Any OpenAI-compatible endpoint works — a local Ollama, LM Studio or vLLM server, or one you run yourself. See [Custom providers](custom-provider.md). Extensions can register more providers with the public extension API, see [Extensions](extensions.md).

The `pig --list-models` command only shows providers for which you have a credential. `pig --list-models <search>` lets you filter the list.

A provider object accepts the following optional fields: `name`, `baseUrl`, `apiKey`, `api`, `oauth`, `headers`, `compat`, `authHeader`, `models` and `modelOverrides`.

The `apiKey` field and the values of `headers` accept either a `$NAME` or `${NAME}` environment variable reference, a literal value, or a leading `!command` where standard out is used as the value.

All entries in `models[]` require an `id` field. A custom model must also specify an `api` field on itself or on the provider object it is in. If you do not, PiG reports the following error and ignores the entry:

```
no "api" specified. Set at provider or model level.
```

## Supply a credential

Setting an environment variable like `GROQ_API_KEY` or `NVIDIA_API_KEY` doesn't grant you access to those providers on its own — with no `models.json` they will still show "No models available." You have to declare the provider first.

Once it is declared, PiG reads a key for it two ways. Set `apiKey` to a `$NAME` or `${NAME}` reference and that variable is used:

```json
{
  "providers": {
    "local-server": {
      "name": "Local server",
      "baseUrl": "https://pi.local.server/v1",
      "apiKey": "$LOCAL_SERVER_API_KEY",
      "models": [
        {
          "id": "local-server-model-1"
        }
      ]
    }
  }
}
```

Or leave `apiKey` out entirely: a provider whose id PiG knows reads its documented variable automatically, so declaring a provider as `groq` picks up `GROQ_API_KEY` with no `apiKey` field at all. A provider id PiG does not know reads nothing from the environment and needs an explicit `apiKey`.

A provider declared without an `apiKey` and without a recognised variable can still be signed in to with `/login` or `pig login`, which stores the credential in `auth.json`.

`PI_CACHE_RETENTION` sets prompt cache retention passed on to providers.

## Authentication

Run `/login <provider>` with a provider ID or display name to configure that provider. Argument completion shows its supported methods. A provider with one method opens its flow directly. An unmatched argument opens a searchable provider list. Without an argument, `/login` starts at the method selector. Escape in its provider list goes back to that selector.

These replies stay in the dialog. Provider settings are saved in the credential's `env` object. API keys are saved exactly as typed, including surrounding spaces. Remove the stored credential with `/logout` to return to environment-only authentication.

Escape in a key or text prompt aborts login without replacing an existing credential. As in Pi, the error reads `Failed to save API key for <Name>: This operation was aborted`. `/logout` lists only stored credentials and does not change environment variables or `models.json`. With nothing stored, it reports that there are no credentials to remove. Matching login options retain their credential-source labels, such as `stored`; logout uses `configured` for the stored credentials it lists.

PiG stores credentials in `~/.pig/agent/auth.json`. Agent startup creates a missing file containing `{}` with owner-only permissions (mode `0600` on POSIX; an owner-only DACL on Windows, D68). Startup leaves existing contents and permissions unchanged. Stored credentials take precedence over environment fallback; a runtime API key can override them for the current process.

`auth.json` can contain API keys and OAuth tokens. Keep it private and do not commit it.

Interactive login prompts marked as secret use PiG's `maskSecretInput` setting (default `true`). **Mask secret input** in `/settings` shows dots, a character count and the last four characters while typing, then retains only the masked preview after submission. Inputs shorter than five characters show no suffix. Set `maskSecretInput` to `false` to restore Pi 1.9.0's plain-text behavior. This configurable feature is recorded as divergence D80. Ordinary text and manual-code prompts remain visible. Credentials still belong in `auth.json` or the provider's credential store; the setting protects dialog and authentication-diagnostic output, not credential storage.

### Load an API key from a command

To use a secret manager without writing the key to disk, set a stored key to a command that starts with `!`:

```json
{
  "local-server": {
    "type": "api_key",
    "key": "!security find-generic-password -ws 'local-server'"
  }
}
```

PiG runs the command when the key is first needed and uses its standard output as the key.

### Provider settings in a credential

A stored API-key credential can include an `env` object. Its values take precedence over the process environment for that provider:

```json
{
  "local-server": {
    "type": "api_key",
    "key": "...",
    "env": {
      "LOCAL_SERVER_ORG_ID": "org-id"
    }
  }
}
```

### OAuth providers

On Windows, PiG passes browser login URLs directly to the Windows URL handler without a command shell. URL parameters and shell metacharacters remain part of the URL.

Device-code login shows the verification URL, user code, and waiting status without opening a browser. Open the displayed link yourself. Browser authorization URL events still open the default browser.

Built-in OAuth targets are `openai-codex`, `openrouter`, and `radius`. Each provider owns its flow: `openai-codex` uses device authorization, while callback-based providers can open a localhost callback server. Tokens are persisted to `auth.json` unless the provider owns another store, and supported providers refresh them when required.

### `pig login` shapes

```
pig login                 # interactive picker
pig login <provider>      # specific provider
pig login --list          # list the targets without reading credentials
pig logout <provider>     # remove credentials for one provider
```

`pig logout` does not unset environment variables or revoke the credential at the provider.

### Credential commands

`pig auth` resolves credentials the way a model request does and writes them for external clients. Each command needs `--provider <provider>`, `--model <model>`, or both.

```
pig auth check --provider openai --json      # ready / not_ready / invalid, exit 0 / 1 / 2
pig auth print-api-key --provider openai     # API key on stdout
pig auth print-bearer-token --provider openai-codex --min-expiry 1h
```

Credential-printing commands write secrets to stdout. `auth check` prints a credential only with `--credentials`.

Use `pig auth check` to confirm that PiG sees a credential before you start a session.

An OAuth login can wait for device authorization or a browser callback. This wait belongs to the provider flow. PiG does not start a model Session while `pig login` runs.

## Radius

Radius is a gateway that speaks Pi's own message protocol, `pi-messages`: PiG posts the conversation to `<baseUrl>/messages` and reads the reply as a stream of Pi events. `/login` → **Sign in with an account** → **Radius** offers a browser sign-in (a callback on `127.0.0.1:1456`) or a device code for signing in from another machine. You can also paste a key with **Sign in with an API key** or set `RADIUS_API_KEY`.

PiG ships Radius's published model list. With credentials configured, PiG fetches the gateway's current list from `<gateway>/v1/config` in the background when interactive or RPC mode starts and after you sign in with `/login`, and caches it in `~/.pig/agent/models-store.json`. Print mode and `--list-models` use the cached list. `PI_OFFLINE` (any value) or `PIG_OFFLINE` (`1`, `true` or `yes`) turns the fetch off. Without Radius credentials, PiG contacts the gateway only while you sign in.

To use another Radius gateway, add a provider with `"oauth": "radius"` to `models.json`. `baseUrl` is required; PiG drops a trailing `v1` path segment to find the gateway. The published model list applies only to the default gateway.

```json
{
  "providers": {
    "radius-dev": { "name": "Radius (dev)", "baseUrl": "http://localhost:8788", "oauth": "radius" }
  }
}
```

Any backend that implements `pi-messages` works as a `models.json` provider with `"api": "pi-messages"`, a `baseUrl` and an `apiKey`.

## Provider resolution

When you select a model through `--model`, `/model`, `Ctrl+P`, or `setModel()`,
PiG parses `provider/model`. Always use provider-qualified model specs from
extensions and helpers; bare IDs default to `openai` and can route incorrectly.

## Provider extensions

Extensions can add inference providers at register time. The host treats the `config` payload as opaque. The host owns lifecycle: providers registered by an extension are unregistered automatically on shutdown, reload failure, or quarantine fission. When a reload replaces an extension whose new register declares the same provider name, the registration is preserved across the swap so streaming completions are not interrupted.

## Troubleshooting

| Symptom | Likely cause | Fix |
|---|---|---|
| `Missing bearer or basic authentication` | No API key in env, no token in `auth.json` | `pig login <provider>` or export the env var. |
| `Model selector shows nothing` | No provider is declared in `models.json`, or none has a credential | Declare the provider, then log in or set its key; check `/login`. |
| Cycling lands on the wrong model | Bare ID in a custom helper | Always pass `provider/model`; see [Models](models.md). |
