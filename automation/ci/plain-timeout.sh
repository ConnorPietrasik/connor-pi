# SPDX-License-Identifier: MIT
# Sourced by test-grouped.sh: the go test -timeout of a plain (non-race) whole-package run, in one place.
# A whole-package go test of the heaviest packages measures well past go test's 10-minute default under load (./ai alone reaches 592.346 s at eight CPUs); three times the worst measure bounds 30m, which matches the plain whole-package ./ai timeout in .github/workflows/ci.yml.
# shellcheck shell=bash
PIG_PLAIN_TIMEOUT="${PIG_PLAIN_TIMEOUT:-30m}"
