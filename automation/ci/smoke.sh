#!/usr/bin/env bash
# The smoke check: does the tool still work? It builds nothing, so run `make pig`
# first. Every check runs against a throwaway PIG_HOME, so the machine's own
# settings, extensions, and credentials cannot change the answer.
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
cd "$ROOT"

PIG_BIN=${PIG_BIN:-$ROOT/bin/pig}
if [[ ! -x "$PIG_BIN" ]]; then
  echo "ERROR: PIG_BIN is not executable: $PIG_BIN" >&2
  echo "Run: make pig" >&2
  exit 2
fi

echo "smoke: pig=$PIG_BIN"
out=$(mktemp -d "${TMPDIR:-/tmp}/pig-smoke.XXXXXXXX")
trap 'rm -rf "$out"' EXIT
fresh_home() { mktemp -d "${TMPDIR:-/tmp}/pig-home.XXXXXXXX"; }
export PIG_HOME=$(fresh_home)

"$PIG_BIN" --version >"$out"/version.txt
[[ -s "$out"/version.txt ]] || { echo "smoke: pig --version printed nothing" >&2; exit 1; }

# The command surface. A command whose handler is gone stops being advertised.
"$PIG_BIN" --help >"$out"/help.txt
for command in auth config diagnose docs extension install list login logout mcp package piglet reload remove setup status uninstall update verify version; do
  grep -q -- "$command" "$out"/help.txt || { echo "smoke: pig --help no longer lists '$command'" >&2; exit 1; }
done

# The docs bundle the binary serves through `pig docs`.
PIG_HOME=$(fresh_home) "$PIG_BIN" docs sync >"$out"/docs-sync.txt
PIG_HOME=$(fresh_home) "$PIG_BIN" docs list >"$out"/docs-list.txt
grep -q 'providers.md' "$out"/docs-list.txt || { echo "smoke: pig docs list has no providers page" >&2; exit 1; }

# The extension pipeline: parse, validate, and report a real example.
"$PIG_BIN" install examples/extensions/go-factory --validate-only --json >"$out"/go-factory.json
grep -q '"valid": true' "$out"/go-factory.json || { echo "smoke: the go-factory example no longer validates" >&2; exit 1; }
grep -q '"hello"' "$out"/go-factory.json || { echo "smoke: the go-factory example reports no commands" >&2; exit 1; }

# The resource and Piglet trees the binary loads at run time.
PIG_HOME=$(fresh_home) "$PIG_BIN" status --json >"$out"/status.json

echo "smoke: ok"