#!/bin/sh
# SPDX-License-Identifier: MIT
# go vet over every package of the module. Arguments are go vet flags (for example
# -tags ...); GOOS, GOARCH and CGO_ENABLED are inherited.
set -eu
go vet "$@" ./...
