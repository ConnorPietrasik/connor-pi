#!/usr/bin/env bash
set -euo pipefail

ROOT=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
OUT_DIR=${PIG_TEST_FIXTURE_DIR:-"$ROOT/tmp/test-fixtures"}
FIXTURE_EXT_BIN="$OUT_DIR/fixture-ext"
SDK_FIXTURE_BIN="$OUT_DIR/sdk-fixture"

mkdir -p "$OUT_DIR"

# build_go_fixture <output-binary> <source-dir> [extra-env ...]
# Always relink through the Go build cache. A timestamp check over only the
# fixture directory misses SDK and host dependencies, leaving tests pointed at
# a stale executable after the contract under test changes.
build_go_fixture() {
  local out="$1" src="$2"
  shift 2
  echo "[test-fixtures] building $(basename "$out") → $out" >&2
  (cd "$src" && env "$@" go build -o "$out" .)
}

# Fixtures inside the root module build through the repository's go.work so
# they always compile against the local extensions/sdk. The root go.mod
# requires the SDK at its release version with no replace (go install needs
# that), so building them with GOWORK=off would download the published SDK,
# or fail before the release tag exists. Standalone fixture modules
# (sdk-fixture) pin the local SDK with their own replace and build with
# GOWORK=off.
# Workspace mode accepts only -mod=readonly or -mod=vendor.
root_goflags=()
for flag in ${GOFLAGS:-}; do
  [[ $flag == -mod=mod ]] || root_goflags+=("$flag")
done
ROOT_GOFLAGS="GOFLAGS=${root_goflags[*]}"
ROOT_GOWORK="GOWORK=$ROOT/go.work"

build_go_fixture "$FIXTURE_EXT_BIN" \
  ./coding/extension/host/subprocess/testdata/fixture-ext/ \
  "$ROOT_GOWORK" "$ROOT_GOFLAGS"

build_go_fixture "$SDK_FIXTURE_BIN" \
  ./coding/extension/host/subprocess/testdata/sdk-fixture/ \
  CGO_ENABLED=0 \
  GOWORK=off

if [[ "${1:-}" == "--exports" ]]; then
  cat <<EOF
export PIG_TEST_FIXTURE_EXT_BIN="$FIXTURE_EXT_BIN"
export PIG_TEST_SDK_FIXTURE_BIN="$SDK_FIXTURE_BIN"
EOF
else
  cat <<EOF
fixture-ext=$FIXTURE_EXT_BIN
sdk-fixture=$SDK_FIXTURE_BIN
EOF
fi
