# SPDX-License-Identifier: MIT
#
# pig's command interface. `make help` lists the targets by group.

.DEFAULT_GOAL := help

PIG_BIN ?= $(HOME)/.local/bin/pig

# go test's 10-minute default package timeout is short for ./coding/cli, which
# measures a whole package in one process (about 800 s here).
GO_TEST_TIMEOUT ?= 30m

# Every build tag that compiles a built-in out of the binary, as a Piglet
# Binary's strip list does. `make vet-stripped` proves those paths still compile.
PIG_STRIP_TAGS := $(shell grep -rhoE '^//go:build .*' --include='*.go' . 2>/dev/null \
	| grep -oE 'pig_strip_[a-z_]+' | sort -u | tr '\n' ' ')

HELP_AWK := BEGIN {FS = ":.*\#\# "} /^\#\#@ / {printf "\n%s\n", substr($$0, 5); next} /^[a-zA-Z0-9_%-]+:.*\#\# / {printf "  %-20s %s\n", $$1, $$2}

##@ Build

build: ## Compile every package (go build ./...)
	go build ./...

pig: ## Build bin/pig from this checkout, with symbols for profiling
	@mkdir -p bin
	CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags "-X github.com/Pi-in-Go/PiG/coding/cli.Build=$$(git rev-parse --short HEAD 2>/dev/null || echo dev)" -o bin/pig ./cmd/pig

install: ## Install a stripped pig to PIG_BIN (default ~/.local/bin/pig)
	@mkdir -p $(dir $(PIG_BIN))
	CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags "-s -w -X github.com/Pi-in-Go/PiG/coding/cli.Build=$$(git rev-parse --short HEAD 2>/dev/null || echo dev)" -o $(PIG_BIN) ./cmd/pig
	@echo "installed: $$($(PIG_BIN) version | sed -n 1p) → $(PIG_BIN)"

node-runtime: ## Regenerate the embedded Node runtime archive and content digest
	go generate ./coding/extension/host/subprocess

sdk-bundles: ## Repack the Go extension SDK bundle internal/gosdkbundle embeds
	go run ./automation/gen/packsdk

clean: ## Remove bin/ and tmp/
	rm -rf bin tmp

##@ Check

test: ## Run every package's tests
	go test -timeout $(GO_TEST_TIMEOUT) ./...

vet: ## Run go vet over every package
	go vet ./...
	$(MAKE) vet-stripped

vet-stripped: ## Run go vet with every pig_strip tag set together
	go vet -tags "$(PIG_STRIP_TAGS)" ./...

lint: ## Run golangci-lint over the root module (fetches the tool on first run)
	go tool golangci-lint run ./...

##@ Modules

tidy: ## Tidy the root module and the workspace sums
	go mod tidy

go-fix: ## Fail when go fix would change any file of the root module or a nested module
	@status=0; diff=$$(go fix -diff ./... 2>&1); \
	if [ -n "$$diff" ]; then echo "$$diff"; status=1; fi; \
	for module in extensions/sdk piglets/pig-bolt; do \
		out=$$(cd $$module && GOWORK=off go fix -diff ./... 2>&1); \
		if [ -n "$$out" ]; then echo "$$module: $$out"; status=1; fi; \
	done; exit $$status

help: ## List targets by group
	@awk '$(HELP_AWK)' Makefile

.PHONY: build pig install node-runtime sdk-bundles clean test vet vet-stripped lint tidy go-fix help