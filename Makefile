# SPDX-License-Identifier: MIT
#
# PiG's command interface. Developers, CI, and coding agents run make targets
# instead of ad hoc shell commands. `make help` lists the targets by group.
#
# Every script behind these targets lives in automation/ (see its README):
# dev/ for setup and local tools, ci/ for gates and test runners, gen/ for
# generators, and release/ for release checks.
# `make smoke` is the fast guard that the tools themselves still work.

.DEFAULT_GOAL := help
# Caches follow XDG_CACHE_HOME; temporary files follow TMPDIR. Sandboxes,
# devcontainers, and hosted runners often forbid writes elsewhere.
PIG_CACHE_HOME ?= $(or $(XDG_CACHE_HOME),$(HOME)/.cache)
# golangci-lint caches absolute package paths. Isolate each checkout so parallel worktrees retain warm results without serving findings from another tree.
GOLANGCI_LINT_CACHE ?= $(PIG_CACHE_HOME)/golangci-lint/$(notdir $(CURDIR))
export GOLANGCI_LINT_CACHE
PIG_TMP ?= $(patsubst %/,%,$(or $(TMPDIR),/tmp))
# macOS mktemp ignores TMPDIR without a template, so recipes always pass one.
MKTEMP = mktemp "$(PIG_TMP)/pig.XXXXXXXX"
MKTEMP_DIR = mktemp -d "$(PIG_TMP)/pig.XXXXXXXX"
PIG_DEV_HOME ?= $(PIG_CACHE_HOME)/pig-dev
# CI restores the Go build cache, test results included, from earlier commits; the cache key misses inputs child processes read, so CI reruns every test. Elsewhere unchanged packages replay their cached results.
GO_TEST_CI_COUNT := $(if $(CI),-count=1)
# Machine-local toolchain and module-proxy settings written by `make setup`.
# Absent on machines that need neither.
-include $(PIG_DEV_HOME)/env.mk
# Development gates select the local SDK through go.work, regardless of env.mk. Standalone-module and publication recipes set GOWORK=off on their own commands.
ifeq ($(GOWORK),off)
unexport GOWORK
endif
# Workspace mode accepts only -mod=readonly or -mod=vendor.
ifneq ($(filter -mod=mod,$(GOFLAGS)),)
export GOFLAGS := $(strip $(filter-out -mod=mod,$(GOFLAGS)))
endif

PIG_BIN ?= $(HOME)/.local/bin/pig
# Gate-only pig binary. It is built through go.work to exercise the developing SDK, then runs with GOWORK=off so the extensions it validates build as standalone modules. module-publication separately verifies the published dependency pins.
CHECK_PIG_BIN := $(CURDIR)/tmp/check-bin/pig

CARGO_TARGET_DIR ?= $(CURDIR)/tmp/test-fixtures/rust-target

export CARGO_TARGET_DIR

SETUP_ARGS ?=
HARNESSES ?= pig
RUNS ?= 10
MODEL ?=
EVAL_RESULTS ?= tmp/evals/overhead.json
LIVE_RUNS ?= 3
EVAL_TASKS_DIR ?=
MUTATIONS ?= 30
SEED ?= 1
PROFILE ?= cpu,heap
BENCH ?= .
BENCH_PKGS ?= ./agent/... ./ai/... ./tui/... ./internal/codingagent/...
BENCH_COUNT ?= 6
SLOP_MAX_VERBOSITY = $(shell sed -n 's/^max_verbosity *= *//p' test/evals/budgets.toml)
SLOP_MAX_EROSION = $(shell sed -n 's/^max_erosion *= *//p' test/evals/budgets.toml)
PIGEVAL := PYTHONPATH=$(CURDIR)/test/evals python3 -m pigeval
HELP_AWK := BEGIN {FS = ":.*\#\# "} /^\#\#@ / {printf "\n%s\n", substr($$0, 5); next} /^[a-zA-Z0-9_%-]+:.*\#\# / {printf "  %-24s %s\n", $$1, $$2}

##@ Start here

setup: ## Install pinned Go, a module-proxy fallback when needed, and bin/pig (SETUP_ARGS=--all adds Node and eval harnesses)
	@./automation/dev/setup.sh $(SETUP_ARGS)

doctor: ## Report every development prerequisite without changing anything
	@./automation/dev/setup.sh --check $(SETUP_ARGS)

help: ## List targets by group
	@awk '$(HELP_AWK)' Makefile
	@echo
	@echo "Scripts: automation/README.md."

##@ Release maintenance

.PHONY: set-version module-publication module-size
set-version: ## Update the release identity, then regenerate the SDK bundles that carry the version (not on a dry run); preserve dependencies unless SET_VERSION_ARGS=--release-modules
	@PIG_CACHE_HOME="$(PIG_CACHE_HOME)" ./automation/ci/with-isolated-pig-home.sh go run ./automation/release/set-version -version "$(VERSION)" $(SET_VERSION_ARGS)
	@$(if $(findstring --dry-run,$(SET_VERSION_ARGS)),:,$(MAKE) sdk-bundles)

module-publication: ## Verify nested Go dependency tags and checksums against their public source
	@./automation/ci/with-isolated-pig-home.sh python3 -B -m unittest automation/ci/test_module_publication.py
	@python3 automation/ci/check-module-publication.py

module-size: ## Fail when the root module zip exceeds the committed byte budget; prove go install of cmd/pig from that zip through a file:// GOPROXY
	@./automation/ci/with-isolated-pig-home.sh go run ./automation/release/modulesize -install

##@ Build

pig: node-runtime ## Build bin/pig from this checkout, with symbols for profiling
	@mkdir -p bin
	CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags "-X github.com/Pi-in-Go/PiG/coding/cli.Build=$$(git rev-parse --short HEAD 2>/dev/null || echo dev)" -o bin/pig ./cmd/pig

clean: ## Remove bin/ and tmp/ (builds, eval results, profiles, benchmarks)
	rm -rf bin tmp

node-runtime: ## Regenerate the embedded Node runtime archive and content digest
	go generate ./coding/extension/host/subprocess

node-runtime-drift: ## Fail when the embedded Node runtime archive or digest differs from runtime-node (regenerate with make node-runtime)
	go test -count=1 ./coding/extension/host/subprocess -run "^TestNodeRuntimeArchiveMatchesSources$$"

# The shims follow the installed oracle, the archive follows the shims: the two gates cover the two links, and make generate runs both writers in that order.

.PHONY: node-runtime-drift

build: node-runtime ## Compile every package (go build ./...)
	go build -buildvcs=false ./...

# install: build pig binary → ~/.local/bin/pig (or PIG_BIN override)
# with embedded git sha + macOS ad-hoc codesign.
install: node-runtime ## Install a stripped pig to PIG_BIN (default ~/.local/bin/pig)
	@mkdir -p $(dir $(PIG_BIN))
	CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags "-s -w -X github.com/Pi-in-Go/PiG/coding/cli.Build=$$(git rev-parse --short HEAD 2>/dev/null || echo dev)" -o $(PIG_BIN) ./cmd/pig
	@[ "$$(uname -s)" = "Darwin" ] && command -v codesign >/dev/null 2>&1 && codesign --force --sign - $(PIG_BIN) >/dev/null 2>&1 || true
	@echo "installed: $$($(PIG_BIN) version | sed -n 1p) → $(PIG_BIN)"

# build-env-daemons: one static pi-env daemon per remote system the SSH bootstrap supports, laid out as the bootstrap
# looks for them: $(ENV_DAEMON_DIR)/pi-env-<platform>-<arch>/pi-env[.exe]. Go links GOOS=android only with cgo, except on
# arm64, so Android on x86-64 runs the static linux/amd64 build with the daemon's target system set to android.
ENV_DAEMON_DIR ?= dist/pi-env
ENV_DAEMON_TARGETS ?= linux/amd64/linux-x64 linux/arm64/linux-arm64 darwin/amd64/darwin-x64 darwin/arm64/darwin-arm64 linux/amd64/android-x64 android/arm64/android-arm64 windows/amd64/windows-x64 windows/arm64/windows-arm64
build-env-daemons: ## Cross-build the pi-env daemon for every remote system SshConnection supports into ENV_DAEMON_DIR
	@set -eu; for target in $(ENV_DAEMON_TARGETS); do \
		goos=$${target%%/*}; rest=$${target#*/}; goarch=$${rest%%/*}; name=$${rest#*/}; \
		exe=pi-env; [ "$$goos" = windows ] && exe=pi-env.exe; \
		target_os=""; case "$$name" in android-*) target_os="-X github.com/Pi-in-Go/PiG/env/daemon.targetOS=android";; esac; \
		mkdir -p "$(ENV_DAEMON_DIR)/pi-env-$$name"; \
		echo "pi-env-$$name"; \
		CGO_ENABLED=0 GOOS=$$goos GOARCH=$$goarch go build -buildvcs=false -trimpath -ldflags "-s -w $$target_os" -o "$(ENV_DAEMON_DIR)/pi-env-$$name/$$exe" ./env/cmd/pi-env; \
	done

##@ Generated files

generate: ## Regenerate the committed generated files: the Piglet strip ID table, the SDK bundles, the Node runtime archive, the docs mirrors and the knowledge graph
	@$(MAKE) piglet-strip-ids
	@$(MAKE) sdk-bundles
	@$(MAKE) node-runtime
	@$(MAKE) knowledge-graph
	@$(MAKE) additive-list
	@$(MAKE) docs-bundle
	@echo "Generated files refreshed. Review and commit the diff."

zone-names: ## Regenerate the long time-zone names Node's ICU prints for date mapping keys (needs Node; output depends on Node's ICU, so it is not part of `make generate`)
	@node automation/gen/generate-zone-names.mjs > internal/yaml12/zonenames_gen.go

intl-tables: ## Regenerate the number and time tables FormatNumber/FormatTime read from the pinned Node's Intl (needs the pinned Node; output depends on its ICU, so it is not part of `make generate`; `go test ./chord/next/surfaces` is the drift check)
	@node automation/gen/generate-intl-tables.mjs > chord/next/surfaces/intl_gen.go.tmp && mv chord/next/surfaces/intl_gen.go.tmp chord/next/surfaces/intl_gen.go || { rm -f chord/next/surfaces/intl_gen.go.tmp; exit 1; }
	@gofmt -w chord/next/surfaces/intl_gen.go

windows-zones: ## Regenerate CLDR's Windows-to-IANA zone mapping that Node's ICU uses to name the host zone on Windows (downloads windowsZones.xml for Node's CLDR release)
	@node automation/gen/generate-windows-zones.mjs > internal/yaml12/windowszones_gen.go

changelog-unreleased: ## Print the Unreleased changelog assembled from the fragments in changelog.d (nothing is written)
	@go run ./automation/ci/changelogfrag

changelog-check: ## Fail on a changelog fragment that is not named <lane>-<sha>.md after a commit reachable from HEAD, is not sections of bullets, or has a "### Fixed" bullet without a reachable <!-- fix: <sha> --> marker; needs the full history (fragments listed in automation/ci/changelogfrag/legacy.txt are exempt from the name and reachability rules, not from the marker rule)
	@go run ./automation/ci/changelogfrag -check

changelog-fold: ## Fold the changelog.d fragments into the VERSION section of CHANGELOG.md and delete them (integrator; rerun at release for later fragments); stops while the Unreleased section holds entries (set-version --move-unreleased moves them) and does not fold into Unreleased
	@test -n "$(VERSION)" || { echo "usage: make changelog-fold VERSION=x.y.z" >&2; exit 2; }
	@go run ./automation/ci/changelogfrag -fold=$(VERSION)

piglet-strip-ids: ## Regenerate the Piglet strip ID table and the strip ID enums of the Piglet JSON Schema from the tool, command, extension and feature registrations
	@go run ./coding/piglet/internal/genstripids

piglet-strip-ids-drift: ## Fail when the Piglet strip ID table or the schema strip ID enums differ from the registrations
	@go run ./coding/piglet/internal/genstripids -check

piglet-strip-build: ## Vet every package and build cmd/pig with every Piglet strip build tag, and run the tests written for a stripped build (D92)
	@tags=$$(go run ./coding/piglet/internal/genstripids -print-tags) && ./automation/ci/go-vet.sh -tags "$$tags" && CGO_ENABLED=0 go build -tags "$$tags" -o /dev/null ./cmd/pig && go test -tags "$$tags" -count=1 -run '^TestStrippedMcpBuild' ./internal/codingagent

# piglet-strip-matrix took 2610 s (43.5 minutes) at 8 CPUs in its default mode, so it is a release gate (release-check) and a nightly job
# (.github/workflows/nightly.yml), not a part of ci-contracts; piglet-strip-guard is the part of it a pull request runs.
piglet-strip-matrix: ## Check cmd/pig under each Piglet strip build tag that strips a model API alone, and under all tags (slow; release-check and nightly): vet every package, test ./ai/ against the set's red list (automation/ci/stripmatrix/red) with ./ai/providers/... and ./durable/harness/..., and run the stripped binary (--list-models, provider-bridge, an extension's complete()). STRIP_MATRIX_SETS=all takes every tag alone, with vet and the binary; STRIP_MATRIX_TESTS=all also runs the tests for every set
	@go run ./automation/ci/stripmatrix -sets $(or $(STRIP_MATRIX_SETS),api) -tests $(or $(STRIP_MATRIX_TESTS),api)

piglet-strip-guard: ## Vet ./ai/... and its tests, live files included, under each Piglet strip build tag that strips a model API alone and under all tags: the fast part of piglet-strip-matrix (ci-contracts)
	@go run ./automation/ci/stripmatrix -guard

# piglet-strip-tests runs the tests of the coding agent under every strip tag set, so a test that needs a built-in a tag compiles out and
# has no build constraint on its file fails in the night it is added. One set is the cost of the ./coding/... and ./internal/codingagent/...
# test run plus a rebuild of what the tag changes (STRIP_TESTS_MINUTES); all 22 sets are the nightly workflow's strip-tests jobs, one per set.
piglet-strip-tests: ## Test ./coding/... and ./internal/codingagent/... under each Piglet strip build tag alone and under all tags (hours; the nightly workflow runs one set per job): STRIP_TESTS_SET='tag,tag' takes one set, as -print-sets lists it
	@go run ./automation/ci/stripmatrix -coding -sets all $(if $(STRIP_TESTS_SET),-set '$(STRIP_TESTS_SET)')

# The SDK bundles are pure Go to regenerate (go generate in each SDK directory): the Go SDK's bundle in the root module (internal/gosdkbundle), the Python, Rust and Lisp bundles (extensions/sdk-py, sdk-rs, sdk-lisp) are sdk.zst, the SDK's files as one zstd frame, and bundle_pack.go, which embeds it with the file list and the staging hash (automation/gen/packsdk). The nested module extensions/sdk keeps the bundle it was published with, a gzip copy of each source under .gz and bundle_embed.go (automation/gen/embed-bundle.go). Each generator keeps an existing frame or copy that already holds the source's text, so only a stale one is rewritten.
sdk-bundles: ## Regenerate the packed SDK bundles (sdk.zst, bundle_pack.go) of the Go, Python, Rust and Lisp SDKs, and the nested Go SDK module's own gzip bundle, from their sources (go generate)
	@for dir in extensions/sdk internal/gosdkbundle extensions/sdk-lisp extensions/sdk-py extensions/sdk-rs; do (cd $$dir && go generate .) || exit 1; done

sdk-bundles-drift: ## Fail when a packed SDK bundle differs from its sources (regenerate with make sdk-bundles)
	@./automation/ci/sdk-bundles-drift.sh

.PHONY: sdk-bundles sdk-bundles-drift generate zone-names intl-tables windows-zones piglet-strip-ids piglet-strip-ids-drift piglet-strip-build piglet-strip-matrix piglet-strip-guard piglet-strip-tests changelog-unreleased changelog-check changelog-fold

##@ Test and lint

vet-native: ## Run native go vet, vet-tags checks, and tagged go vet
	./automation/ci/go-vet.sh
	./automation/ci/vet-tags.sh check
	python3 -B -m unittest discover -s automation/ci -p test_vet_tags.py
	./automation/ci/go-vet.sh -tags "$$(./automation/ci/vet-tags.sh tags)"

vet-platforms: ## Run cross-platform go vet for every platform declared in automation/ci/vet-tags.txt
	./automation/ci/vet-tags.sh platforms | while read -r vars; do env $$vars ./automation/ci/go-vet.sh || exit 1; done

vet: vet-native vet-platforms ## Run go vet on every package: natively, once for each platform and once with every build tag the tree declares (automation/ci/vet-tags.txt; vet-tags.sh check fails on a tag or an operating system without a row)

LINT_BASE ?= main

lint: ## Run golangci-lint over the repository (part of make check)
	@echo "Running golangci-lint..."
	go tool golangci-lint run --allow-parallel-runners --build-tags=integration,live,parity ./...
	@echo "Running golangci-lint over the go.work modules the root pattern does not reach..."
	for module in extensions/sdk piglets/pig-bolt; do (cd $$module && go tool golangci-lint run --allow-parallel-runners --build-tags=integration,live,parity --config $(CURDIR)/.golangci.yml ./...) || exit 1; done
	@echo "Checking the Durable core import boundary (no encoding/json, reflect or template in the Wasm closure)..."
	go test -count=1 ./durable/core/contracttest/boundary/

# Like go list ./..., exclude testdata directories, including nested fixture modules, and packages whose Go files all carry a
# build constraint for another platform (for example the wasm-only durable core), which golangci-lint cannot type-check natively.
lint-changed: ## Lint whole changed Go files in changed packages against LINT_BASE (default main)
	@base=$$(git merge-base HEAD "$(LINT_BASE)") || { echo "lint-changed: cannot find merge base with $(LINT_BASE)" >&2; exit 2; }; \
	changed_go=$$({ git diff --name-only "$$base"...HEAD; git diff --name-only; git diff --name-only --cached; git ls-files --others --exclude-standard; } | awk '/\.go$$/ && !/(^|\/)testdata\//' | sort -u); \
	if [ -z "$$changed_go" ]; then echo "lint-changed: no changed Go files"; exit 0; fi; \
	packages=$$(printf '%s\n' "$$changed_go" | while IFS= read -r file; do dir=$${file%/*}; [ "$$dir" = "$$file" ] && dir=.; [ -d "$$dir" ] && printf './%s\n' "$$dir"; done | sort -u); \
	packages=$$(printf '%s\n' "$$packages" | while IFS= read -r pkg; do [ -n "$$(go list -e -f '{{.GoFiles}}{{.TestGoFiles}}{{.XTestGoFiles}}' "$$pkg" 2>/dev/null | tr -d '[] ')" ] && printf '%s\n' "$$pkg"; done); \
	if [ -z "$$packages" ]; then echo "lint-changed: no changed Go packages"; exit 0; fi; \
	echo "Running golangci-lint on changed packages: $$(printf '%s' "$$packages" | tr '\n' ' ')"; \
	go tool golangci-lint run --allow-parallel-runners --build-tags=integration,live,parity --new-from-rev="$$base" --whole-files $$packages

# Fast inner-loop gate. Build + vet + the smoke tests. Use between edits.
dev: build vet smoke ## Fast inner loop: build, vet, and the smoke tests

# smoke is the guard against deleting a tool by accident: it builds bin/pig,
# requires every command to still answer, reads the docs bundle, and validates a
# real example extension. test/toolguard reads the same inventory out of the
# Makefile and the help text, so `go test ./...` catches it without a build.
smoke: pig ## Build pig, then check its commands, docs bundle, and extension validation still work
	@./automation/ci/smoke.sh

.PHONY: smoke

test: test-prereqs ## Grouped Go tests with locked fixtures and safe concurrency
	@./automation/ci/test-grouped.sh

# Warms the caches make test reads, so a later run starts warm.
test-warm: ## Build the Go, Rust SDK and Pi daemon fixture caches once so later test runs are warm (docs/testing/warm-caches.md)
	@./automation/ci/test-warm.sh

.PHONY: test-warm

test-changed: test-prereqs ## Test only packages the change affects (TEST_BASE, default @{upstream}); -race on edited packages; JSON timings in tmp/test-changed
	@./automation/ci/test-grouped.sh changed

.PHONY: test-changed

test-fast-unit: ## Pure-Go fast unit tier (go test -short across core packages; skips subprocess E2E/oracle tests)
	@./automation/ci/test-grouped.sh fast-unit

.PHONY: test-fast-unit



.PHONY: test-aot-conformance test-pig-bolt-build

# Every maintained nested Go module must pass without workspace assistance.
# Fixture modules are included because they exercise the same clean-clone
# dependency boundaries as independently distributed modules.
# GO_NESTED_MODULES is the list of them. test-sdk-go and test-go-modules test
# each one and go-fix-clean runs go fix in each one, always with GOWORK=off.
GO_NESTED_MODULES := \
	extensions/sdk \
	automation/ci/hermeticcheck \
	coding/cli/testdata/login-preview \
	coding/extension/host/subprocess/testdata/sdk-fixture \
	examples/extensions/go-factory \
	examples/extensions/plan-mode \
	piglets/pig-bolt \
	piglets/standard

test-sdk-go: ## Test the Go extension SDK module on its own
	@cd extensions/sdk && GOWORK=off go test $(GO_TEST_CI_COUNT) ./...

test-go-modules: test-sdk-go ## Test every maintained nested Go module with GOWORK=off
	@set -eu; \
	for module in $(filter-out extensions/sdk,$(GO_NESTED_MODULES)); do \
		echo "testing Go module: $$module"; \
		(cd "$$module" && GOWORK=off go test $(GO_TEST_CI_COUNT) ./...); \
	done

test-pig-bolt-build: ## Build a compiled host with the pinned Pi-Bolt compiler (the Piglet's installer downloads and verifies it) and start it: the guard against a compiler release that crashes on PiG's runtime tree
	@cd piglets/pig-bolt && GOWORK=off PIG_AOT_TEST_DOWNLOAD=1 go test ./extensions/boltruntime -run '^(TestBuildCompilesAnExtensionSetAndTheHostRegistersIt|TestBuildCompilesAnExtensionThatLocatesItselfAndItFindsItsFiles|TestBuildRefusesWhatTheRewriteCannotPin)$$' -count=1 -timeout 20m -v

test-aot-conformance: ## Run the extension conformance suite on the compiled Pi-Bolt host (needs PIG_AOT_TEST_COMPILER, the Pi-Bolt 1.1.2 runtime executable)
	@piglets/pig-bolt/conformance.sh

# The Rust SDK's own unit tests. `test` builds the Rust conformance fixtures,
# which compiles the SDK library but not its test targets, so a test-only break
# such as a struct literal missing a newly added field compiles clean and ships.
# That is exactly how ReadyMsg.state reached main red.
test-sdk-rs: ## Run the Rust extension SDK's unit tests
	@cd extensions/sdk-rs && cargo test --quiet

# Every tracked Rust crate (the SDK, the example, the conformance and parity fixtures, the benchmark extension) must be rustfmt-clean and clippy-clean with warnings denied.
# Needs the rustfmt and clippy components: rustup component add rustfmt clippy
lint-rust: ## cargo fmt --check and cargo clippy --all-targets -D warnings over every Rust crate
	@./automation/ci/lint-rust.sh

# The Python SDK's pytest suite, in a cached venv holding the hash-locked dev dependencies. Regenerate the lock after
# changing the dev group in extensions/sdk-py/pyproject.toml with the command at the top of requirements-dev.txt.
test-sdk-py: ## Run the Python extension SDK's pytest suite with its hash-locked dev dependencies
	@PIG_CACHE_HOME="$(PIG_CACHE_HOME)" ./automation/ci/test-sdk-py.sh

# The same suite under CPython 3.11, the oldest interpreter the SDK supports (requires-python >=3.11): its JSON reader is bound by the recursion limit, so tests/test_deep_frames.py guards that
# a frame of the 10000 levels the host sends is still read there. PIG_SDK_PY_311 names the interpreter; CI installs one with actions/setup-python.
PIG_SDK_PY_311 ?= python3.11
test-sdk-py-311: ## Run the Python extension SDK's pytest suite under CPython 3.11 (PIG_SDK_PY_311 names the interpreter)
	@command -v "$(PIG_SDK_PY_311)" >/dev/null || { echo "test-sdk-py-311: no Python 3.11 interpreter at $(PIG_SDK_PY_311): install one or set PIG_SDK_PY_311" >&2; exit 1; }
	@"$(PIG_SDK_PY_311)" -c 'import sys; sys.exit(0 if sys.version_info[:2] == (3, 11) else "test-sdk-py-311: $(PIG_SDK_PY_311) is Python %d.%d, not 3.11" % sys.version_info[:2])'
	@PIG_CACHE_HOME="$(PIG_CACHE_HOME)" PIG_SDK_PY_PYTHON="$(PIG_SDK_PY_311)" ./automation/ci/test-sdk-py.sh

.PHONY: test-sdk-py test-sdk-py-311 lint-sdk-py lint-shell

# The Python SDK's ruff check, the one the Security workflow's Source assurance job runs (ruff is pinned in automation/ci/security-tools.in; install: pip install -r automation/ci/security-tools.txt).
# The binary embeds extensions/sdk-py (sdk.zst, bundle_pack.go): after ruff the target runs the pack drift check, so a source change without make sdk-bundles fails here and not only in CI Bookkeeping.
lint-sdk-py: ## ruff check over the Python extension SDK and the drift check of its packed bundle (the Security workflow runs this target)
	@command -v ruff >/dev/null || { echo "lint-sdk-py: ruff not found; pip install --require-hashes -r automation/ci/security-tools.txt" >&2; exit 1; }
	ruff check extensions/sdk-py
	@./automation/ci/sdk-bundles-drift.sh extensions/sdk-py

# ShellCheck over the tracked shell scripts, the one the Security workflow's Source assurance job runs. It fails when the installed ShellCheck is not the
# version pinned in automation/ci/install-shellcheck.sh (the one place the version lives).
lint-shell: ## ShellCheck (CI's pinned version) over the tracked shell scripts under automation and docs/site/public (the Security workflow runs this target)
	@./automation/ci/lint-shell.sh

# The Lisp SDK's own tests (JSON vectors, the wire against an in-process fake host), run by the pinned SBCL that
# automation/ci/install-sbcl.sh builds; PIG_SBCL names it. A missing SBCL fails: it is an environment failure, never a skip.
test-sdk-lisp: ## Run the Lisp extension SDK's own tests with the pinned SBCL
	@./automation/ci/test-sdk-lisp.sh

.PHONY: test-sdk-lisp

# D205's terminal-engine A/B test: the scroll-region frames and Pi's bytes (PIG_TUI_SCROLL_ROWS=0) of a corpus the tui package generates,
# replayed through xterm.js, alacritty_terminal, wezterm-term, libvterm and pyte, which must show the same screen after every frame.
# Builds the pinned engines from their locks (docs/testing/term-engines.md); a missing toolchain fails, never skips.
test-term-engines: ## Replay D205's scroll-region and Pi-byte frames through five terminal emulators and require equal screens
	@./automation/ci/test-term-engines.sh

.PHONY: test-term-engines

# The SDK scenario table (test/extension-conformance/sdkscenarios) runs once per SDK through the real host, with the Go, Node, Python, Rust and Lisp scenario drivers, and each SDK must produce the observation the table gives. A row in a scenario's Red map must still produce exactly its recorded Got, so the lane that fixes it deletes the entry and a regression inside a red row still fails. CI runs it in the test-conformance shard and in the Windows and macOS extension-conformance shards, because it is a test of ./test/extension-conformance; this target runs it alone, with the wiring checks that tie the table to the wire methods the code derives.
test-sdk-conformance: ## Run the SDK conformance scenario table against every extension SDK through the real host
	@go test ./test/extension-conformance -run '^TestSDKScenarios$$' $(GO_TEST_CI_COUNT)
	@go test ./test/wiring -run 'TestScenarioCoversNameRealWireMethods|TestEveryAuthObjectMethodIsExercisedByAScenario' $(GO_TEST_CI_COUNT)

test-mcp-conformance: ## Run the official MCP client conformance suite against PiG's MCP client (needs network the first time; see test/mcp-conformance/README.md)
	@go run ./test/mcp-conformance/run $(MCP_CONFORMANCE_ARGS)

# Resolve the selected Rust toolchain before validators replace HOME so tool-manager shims do not select a different compiler.
examples-check: test-prereqs pig ## Build and validate every example extension
	@set -eu; tmp=$$($(MKTEMP_DIR)); trap 'rm -rf "$$tmp"' EXIT; \
		rust_root=$$(rustc --print sysroot); \
		case "$${OSTYPE:-}" in msys*|cygwin*) rust_root=$$(cygpath -u "$$rust_root");; esac; \
		export PATH="$$rust_root/bin:$$PATH"; \
		cd examples/extensions/rust-factory && cargo build --release --quiet; \
		cd "$(CURDIR)"; \
		for extension in \
			examples/extensions/go-factory \
			examples/extensions/rust-factory \
			examples/extensions/python-factory \
			examples/extensions/node-factory; do \
			name=$$(basename "$$extension"); \
			echo "validating example extension: $$extension"; \
			./automation/ci/with-isolated-pig-home.sh "$(CURDIR)/bin/pig" install --validate-only --json "$$extension" >"$$tmp/$$name.json"; \
			python3 -c 'import json,sys; data=json.load(open(sys.argv[1])); assert data["valid"], data; assert not data.get("diagnostics"), data.get("diagnostics")' "$$tmp/$$name.json"; \
		done

test-prereqs: ## Require every toolchain the core suite exercises
	@missing=""; \
	for tool in go git node npm python3 cargo rustc tmux; do \
		command -v "$$tool" >/dev/null 2>&1 || missing="$$missing $$tool"; \
	done; \
	command -v "$${PIG_SBCL:-sbcl}" >/dev/null 2>&1 || missing="$$missing sbcl(PIG_SBCL)"; \
	if [ -n "$$missing" ]; then \
		echo "missing required Pig test toolchains:$$missing" >&2; \
		exit 1; \
	fi
	@echo "test prerequisites: go, git, node, npm, python3, cargo, rustc, tmux, sbcl"

test-fixtures: ## Build the Go and Rust extension fixtures that tests load
	@./automation/ci/test-fixtures.sh

# arm64 fuses float x*y+z into one rounding (FMA); JavaScript never does, so a Pi-derived score can differ by one ulp on arm64
# (macOS runners). The oracle tests that pin such numbers run here as a linux/arm64 binary under qemu user emulation.
# Install qemu-user (qemu-aarch64 or qemu-aarch64-static); the target fails when it is missing rather than passing without running.

test-stress: ## Stress the grouped Go test scheduler under higher contention
	@./automation/ci/test-grouped.sh stress

# Deterministic tmux-driven integration tier: real pig in a real pty, faux
# provider, no network. Carries the signal guards, which cover shutdown paths
# no unit test reaches (extension cleanup on SIGTERM, SIGINT aborting the
# operation rather than the session). Tests needing external extension sources
# skip themselves.
test-integration: ## Deterministic tmux tier: real pig, faux provider, no network
	@./automation/ci/integration-tests.sh fast

# The message pipeline against the pinned Pi with a large budget (cases per target and mode, PIPELINE_CASES). make test already runs it with the cheap-gate budget.


# Race + goroutineleak gate for the interactive TUI concurrency model. Locks in
# the single-main-loop ownership invariant: a future off-loop UI touch fails
# here instead of shipping a latent data race. See automation/ci/test-race.sh.
test-race: ## Race and goroutine-leak gate for the TUI concurrency model
	@./automation/ci/test-race.sh

# The nightly workflow runs these outside make check: whole-package -race on the concurrency owners, and every Fuzz target for PIG_FUZZ_TIME.
# test-race-nightly runs go test without test-fixtures.sh, so do not hand Makefile's unfilled default CARGO_TARGET_DIR to TestMain (which otherwise skips the warmed SharedCargoTargetDir).
test-race-nightly: ## Whole-package -race and goroutine-leak gate (nightly)
	@$(if $(filter file,$(origin CARGO_TARGET_DIR)),env -u CARGO_TARGET_DIR )./automation/ci/test-race-nightly.sh

fuzz-nightly: ## Run every Fuzz target for PIG_FUZZ_TIME, default 30s (nightly)
	@./automation/ci/fuzz-nightly.sh

# The fast tier runs a covering subset of each sweep that sends every combination of inputs and options through Pi's own code; this runs the full
# product. Pi resizes an image in a new worker thread per call, so the full PNG sweep (7952 cases) takes 150 s on 4 CPUs, 97% of it in Pi.

.PHONY: test-race-nightly fuzz-nightly

# go-fix-clean enforces AGENTS.md rule #3 (Go 1.27 idiom compliance).
# `go fix -diff ./...` must produce zero output in the root module and in
# every maintained nested Go module (GO_NESTED_MODULES): ./... stops at a
# nested go.mod, so the root run alone never reads those. If this target
# fails, run `go fix ./...` in the module it names (GOWORK=off in a nested
# one), manually validate any suggestions that would change observable
# behavior (e.g. type changes like `slices.Contains` returning bool vs a
# string flag), then commit.
go-fix-clean: ## Fail when go fix would change any file of the root module or of a maintained nested Go module
	@# Judge the diff on stdout; stderr (tool warnings) passes through. go fix
	@# exits non-zero when it has a diff, so a failure without one is an error
	@# (a go list that fails is one). third_party holds vendored upstream source
	@# kept byte-identical except for the edits its FORK.md lists, so go fix
	@# does not modernize it.
	@for module in . $(GO_NESTED_MODULES); do \
		status=0; diff_output=$$( \
			if [ "$$module" != . ]; then cd "$$module" || exit 1; export GOWORK=off; fi; \
			packages=$$(go list ./...) || exit 1; packages=$$(printf '%s\n' $$packages | grep -v '/third_party/'); \
			go fix -diff $$packages) || status=$$?; \
		if [ -n "$$diff_output" ]; then \
			echo "FAIL: go fix -diff produced output in Go module $$module (AGENTS.md rule #3)."; \
			if [ "$$module" = . ]; then echo "Run \`go fix ./...\` and validate suggestions before committing."; \
			else echo "Run \`(cd $$module && GOWORK=off go fix ./...)\` and validate suggestions before committing."; fi; \
			echo "Files go fix would change:"; \
			echo "$$diff_output" | sed -n 's/^+++ \(.*\) (new)$$/  \1/p'; \
			echo "First 40 lines of diff:"; \
			echo "$$diff_output" | head -40; \
			exit 1; \
		fi; \
		if [ "$$status" -ne 0 ]; then echo "FAIL: go fix -diff exited $$status without a diff in Go module $$module."; exit 1; fi; \
	done
	@echo "go fix: clean (Go 1.27 idioms compliant) in the root module and $(words $(GO_NESTED_MODULES)) nested Go modules"

# gui-import-guard keeps the dependency one-way: plugin UI code may import chord, chord never imports it.
gui-import-guard: ## Fail when chord imports a plugin UI package
	@./automation/ci/check-gui-import-guard.sh

# any-trap counts the decodes of JSON into any, map[string]any, []any and type parameters (automation/ci/anytrap):
# each builds a tree of boxed values. The counts in automation/ci/anytrap/baseline.toml may only shrink.
any-trap: ## Fail on JSON decodes into interface values the baseline does not list (ratchet)
	@./automation/ci/cached-gate.sh any-trap -- go run ./automation/ci/anytrap

# perf-lint finds known performance antipatterns (JSON round trips as clone, marshal-to-compare, regexp compiled in a function, message-history clones, env/stat and Sprintf in loops in the hot packages; automation/ci/perflint). A proven cold site carries //perf:ok <reason>; the rest are ratcheted in baseline.toml, which may only shrink.
perf-lint: ## Fail on performance antipatterns the baseline does not list (ratchet)
	@./automation/ci/cached-gate.sh perf-lint -- go run ./automation/ci/perflint

# docs-drift gates the shipped docs bundle against the code it describes: every
# documented command must exist, every listable command must be documented, and
# every page must be reachable from the index.
docs-drift: ## Fail when generated documentation no longer matches its source
	@python3 automation/gen/gen-knowledge-graph.py --check
	@python3 automation/gen/gen-additive-list.py --check
	@python3 automation/gen/gen-docs-bundle.py --check
	@# -count=1: public_claims_test.go runs check-public-claims.py, whose file reads the go test cache cannot see.
	@go test ./test/docs-drift/ -count=1

npm-dist-test: ## Unit-test the npm package generator and launcher
	@python3 -m unittest automation/release/npm/test_pack_npm.py
	@node --test automation/release/npm/launcher.test.js

npm-dist-e2e: ## Cross-build, npm pack, install and run pig through the npm launcher
	@automation/release/npm/e2e-local.sh

standard-check: ## Verify PiG Standard requires and resolves only fused extensions
	@# -count=1: these tests build extensions in child go processes, whose source reads the go test cache cannot see.
	@go test ./coding/cli -run '^TestPiGStandardRequiresAndResolvesOnlyFusedExtensions$$' -count=1
	@go test ./coding/pigletbuild -run '^TestRunBuildRejectsRequiredFusedFallback$$' -count=1
	@go test ./coding/extension/host/subprocess -run '^TestHost_MixedFusedPackedAndIsolatedExtensions$$' -count=1
	@go build -buildvcs=false -o $(CHECK_PIG_BIN) ./cmd/pig
	@GOWORK=off ./automation/ci/with-isolated-pig-home.sh "$(CHECK_PIG_BIN)" install --validate-only --json piglets/standard/extensions/piglogin >/dev/null
	@GOWORK=off ./automation/ci/with-isolated-pig-home.sh "$(CHECK_PIG_BIN)" install --validate-only --json piglets/standard/extensions/pigrunner >/dev/null
	@GOWORK=off ./automation/ci/with-isolated-pig-home.sh "$(CHECK_PIG_BIN)" install --validate-only --json piglets/standard/extensions/angrypigs >/dev/null
	@GOWORK=off ./automation/ci/with-isolated-pig-home.sh "$(CHECK_PIG_BIN)" install --validate-only --json piglets/standard/extensions/bunruntime >/dev/null
	@GOWORK=off ./automation/ci/with-isolated-pig-home.sh "$(CHECK_PIG_BIN)" piglet validate piglets/standard/pig-standard.yaml >/dev/null
	@GOWORK=off ./automation/ci/with-isolated-pig-home.sh "$(CHECK_PIG_BIN)" piglet validate piglets/pig-bolt/pig-bolt.yaml >/dev/null
	@GOWORK=off ./automation/ci/with-isolated-pig-home.sh "$(CHECK_PIG_BIN)" piglet validate piglets/pig-bolt/pig-aot.yaml >/dev/null

##@ Gates

startup-proxies: ## Run deterministic startup allocation, cache, encoding, and artifact guards
	@automation/ci/with-isolated-pig-home.sh python3 automation/perf/startup_proxies.py
	@automation/ci/with-isolated-pig-home.sh python3 -m unittest discover -s automation/perf -p 'test_*.py'

.PHONY: startup-proxies

##@ Evals and performance

evals: pig ## Measure harness overhead against the mock model (HARNESSES=all for every installed harness)
	@$(PIGEVAL) overhead --harnesses $(HARNESSES) --runs $(RUNS) --pig bin/pig --out $(EVAL_RESULTS)
	@$(PIGEVAL) report $(EVAL_RESULTS) --out $(EVAL_RESULTS:.json=.md)

evals-requests: pig ## Save every request body and diff the first two HARNESSES (default: pig against pi)
	@$(PIGEVAL) requests --harnesses $(HARNESSES) --pig bin/pig --diff

evals-live: pig ## Run test/evals/tasks with a real model: make evals-live MODEL=provider/model
	@test -n "$(MODEL)" || { echo "evals-live: set MODEL, for example MODEL=anthropic/claude-sonnet-5" >&2; exit 2; }
	@$(PIGEVAL) live --harnesses $(HARNESSES) --pig bin/pig --model "$(MODEL)" --runs $(LIVE_RUNS) $(if $(EVAL_TASKS_DIR),--tasks-dir $(EVAL_TASKS_DIR)) --out tmp/evals/live.json
	@$(PIGEVAL) report tmp/evals/live.json --out tmp/evals/live.md

evals-mutate: ## Generate seeded bug-fix tasks from real Go files (MUTATIONS=30 SEED=1) into tmp/evals/mutation-tasks
	@$(PIGEVAL) mutate --count $(MUTATIONS) --seed $(SEED) --out tmp/evals/mutation-tasks

evals-publish: ## Copy a reviewed EVAL_RESULTS run to test/evals/results/latest.json and regenerate docs/site/docs/evals.md
	@test -f "$(EVAL_RESULTS)" || { echo "evals-publish: $(EVAL_RESULTS) not found; run make evals first" >&2; exit 2; }
	@cp "$(EVAL_RESULTS)" test/evals/results/latest.json
	@$(PIGEVAL) report test/evals/results/latest.json --out docs/site/docs/evals.md

evals-test: ## Unit-test pigeval, the eval harness
	@PYTHONPATH=$(CURDIR)/test/evals python3 -m unittest discover -s test/evals/tests -q

perf-check: ## Apply test/evals/budgets.toml (latency, memory, and request-size ceilings) to EVAL_RESULTS
	@$(PIGEVAL) check $(EVAL_RESULTS)

perf-scoreboard: ## Render docs/performance/scoreboard.md from automation/perf/scoreboard.toml, ratchet.toml and the last measurement
	@python3 automation/perf/scoreboard.py render

perf-scoreboard-check: ## Fail when the scoreboard registry names a missing test or ceiling, or docs/performance/scoreboard.md is stale
	@python3 automation/perf/scoreboard.py render --check

perf-scoreboard-measure: ## Run every count gate, record the counts in automation/perf/scoreboard-measured.json and render the scoreboard
	@automation/ci/with-isolated-pig-home.sh python3 automation/perf/scoreboard.py measure

PERF_RATCHET_BASE ?= @{upstream}
perf-ratchet-check: ## Fail when a ceiling in automation/perf/ratchet.toml rose or vanished since PERF_RATCHET_BASE without a Perf-Ratchet-Raise/Retire trailer
	@python3 automation/perf/scoreboard.py ratchet --base "$(PERF_RATCHET_BASE)"

.PHONY: perf-scoreboard perf-scoreboard-check perf-scoreboard-measure perf-ratchet-check

profile: pig ## Profile one prompt round trip (PROFILE=cpu,heap,allocs,block,mutex,trace) into tmp/profile
	@$(PIGEVAL) profile --pig bin/pig --kinds $(PROFILE) --out tmp/profile

pgo: pig ## Merge CPU profiles from repeated round trips into tmp/pgo/default.pgo for a profile-guided build
	@$(PIGEVAL) profile --pig bin/pig --kinds cpu --runs 20 --out tmp/pgo --merge tmp/pgo/default.pgo

slop: ## Measure erosion and clone verbosity (SlopCodeBench metrics) and list the heaviest functions
	@go run ./automation/ci/slopmetrics -top 15

slop-check: ## Fail when erosion or verbosity exceed the ratchet in test/evals/budgets.toml [slop]
	@go run ./automation/ci/slopmetrics -top 0 -max-verbosity $(SLOP_MAX_VERBOSITY) -max-erosion $(SLOP_MAX_EROSION) >/dev/null && echo "slop-check: within verbosity $(SLOP_MAX_VERBOSITY), erosion $(SLOP_MAX_EROSION)"

bench: ## Run Go benchmarks into tmp/bench/current.txt (BENCH=regex, BENCH_PKGS, BENCH_COUNT=6)
	@mkdir -p tmp/bench
	@go test -run '^$$' -bench '$(BENCH)' -benchmem -count $(BENCH_COUNT) $(BENCH_PKGS) > tmp/bench/current.txt; status=$$?; cat tmp/bench/current.txt; exit $$status

bench-base: ## Keep the last benchmark run as the base for bench-compare
	@cp tmp/bench/current.txt tmp/bench/base.txt

bench-compare: ## Compare the last benchmark run with the base by median; fails above a 5% regression
	@$(PIGEVAL) benchcmp tmp/bench/base.txt tmp/bench/current.txt --fail

##@ Benchmarks (bench/evals: pinned arms, no live key outside task-completion benches)

# Every arm is installed at the version and checksum in bench/evals/arms.lock into a throwaway directory and deleted afterwards.
# No-spend benches (overhead, reliability, longhistory, durable) run against a local mock endpoint with a dummy key and fail on any egress.
BENCH_PY := cd bench/evals && python3 -m pigbench
BENCH_ARMS ?= all
BENCH_SEED ?= 20261009
BENCH_OUT ?= $(CURDIR)/tmp/bench

bench-test: ## Unit tests for the benchmark tooling (stub harnesses with known timings, negative controls)
	@cd bench/evals && python3 -m unittest discover -s tests -t . -q
	@cd bench/local && python3 -m unittest discover -s tests -q
	@cd bench/compare && python3 -m unittest discover -s tests -q && python3 arms.py check

bench-lock-verify: ## Check arms.lock against its committed package-lock files (BENCH_ONLINE=1 also re-downloads each tarball)
	@$(BENCH_PY) lock verify $(if $(BENCH_ONLINE),--online)

bench-lock-bump: ## Re-pin one arm: make bench-lock-bump ARM=codex VERSION=0.163.0 (rewrites arms.lock and its package-lock file)
	@test -n "$(ARM)" -a -n "$(VERSION)" || { echo "bench-lock-bump: set ARM and VERSION" >&2; exit 2; }
	@$(BENCH_PY) lock bump $(ARM) $(VERSION)

bench-arms: ## Install every arm into a throwaway directory, check checksums and versions, delete it
	@$(BENCH_PY) arms --arms $(BENCH_ARMS)

bench-overhead: ## Harness overhead vs a scripted model: startup, print, PTY, RPC, 10 extensions, 1,000-turn session with compaction
	@$(BENCH_PY) overhead --arms $(BENCH_ARMS) --seed $(BENCH_SEED) --out $(BENCH_OUT)/overhead $(BENCH_OVERHEAD_ARGS)

bench-reliability: ## HTTP 429/500, disconnects, kill mid-tool-call, SIGTERM: pass or fail per fault per arm, scored against Pi
	@$(BENCH_PY) reliability --arms $(BENCH_ARMS) --seed $(BENCH_SEED) --out $(BENCH_OUT)/reliability $(BENCH_RELIABILITY_ARGS)

bench-startup: ## `--version` of every arm under hyperfine 2.0 (--shell=none): wall, CPU, peak resident memory; arms rotate each round
	@$(BENCH_PY) startup --arms $(BENCH_ARMS) --seed $(BENCH_SEED) --out $(BENCH_OUT)/startup $(BENCH_STARTUP_ARGS)

bench-aggregate: ## One report from several machines' raw.json files: make bench-aggregate DIRS="dirA dirB" (per-architecture tables and a cross-architecture summary)
	@test -n "$(DIRS)" || { echo "bench-aggregate: set DIRS" >&2; exit 2; }
	@$(BENCH_PY) aggregate $(abspath $(DIRS)) --out $(BENCH_OUT)/aggregate $(BENCH_AGGREGATE_ARGS)

bench-soak: ## Steady scripted turns for BENCH_SOAK_HOURS (default 24) on PiG and Pi at once; processes, threads, descriptors and memory sampled each minute and judged flat
	@$(BENCH_PY) soak --hours $(or $(BENCH_SOAK_HOURS),24) --seed $(BENCH_SEED) --out $(BENCH_OUT)/soak $(BENCH_SOAK_ARGS)

bench-local: ## Harness cost against a pinned local llama.cpp server and model (BENCH_LOCAL_ARGS; see bench/local/README.md); results are provisional
	@python3 bench/local/localrun.py --out $(BENCH_OUT)/local $(BENCH_LOCAL_ARGS)
	@python3 bench/local/report.py $(BENCH_OUT)/local/raw.json

bench-longhistory: ## Sessions of ~1M tokens, and ~3M across 3 compactions: open, resume, RSS, frames, keystrokes, resize, append
	@$(BENCH_PY) longhistory --arms $(BENCH_ARMS) --seed $(BENCH_SEED) --out $(BENCH_OUT)/longhistory $(BENCH_LONGHISTORY_ARGS)

bench-harbor: ## Harbor: write and validate job configs and check the Pi converter against PiG (needs HARBOR_PYTHON); runs no job
	@$(BENCH_PY) harbor-plan --out $(BENCH_OUT)/harbor/jobs $(BENCH_HARBOR_ARGS)
	@$(BENCH_PY) harbor-compat --arms pig-0.5 pig-0.4.1 pi-1.1.0 --seed $(BENCH_SEED) --out $(BENCH_OUT)/harbor

bench-report: ## Re-render report.md and summary.csv from a raw.json: make bench-report DIR=tmp/bench/overhead
	@test -n "$(DIR)" || { echo "bench-report: set DIR" >&2; exit 2; }
	@$(BENCH_PY) report $(abspath $(DIR))

##@ Docs

additive-list: ## Regenerate the agent docs page additive-features.md from docs/additive-features.md
	@python3 automation/gen/gen-additive-list.py

docs-bundle: ## Regenerate the shared pages of the agent docs bundle, the glossary and the customize chooser from the site pages (internal/pigdocs/bundle-manifest.json), then the compressed pages the binary embeds (go generate)
	@python3 automation/gen/gen-docs-bundle.py
	@cd internal/pigdocs && go generate .

knowledge-graph: ## Regenerate the knowledge graph page, JSON-LD, and Mermaid from docs/knowledge-graph/pig.graph.json
	@python3 automation/gen/gen-knowledge-graph.py

##@ Upstream and catalogs

generate-schemas: ## Regenerate docs/schemas/*.schema.json, the JSON Schemas of models.json, settings.json, keybindings.json and themes, and docs/site/docs/models-configuration.md (Pi scripts/generate-schemas.ts and generate-references.ts)
	@go run ./cmd/generate-schemas

# The one target that fetches: it replaces the recording of the upstream responses (models.dev, OpenRouter, Vercel AI Gateway, NVIDIA NIM, Radius; no key), then
# rebuilds the oracle Pi over it and regenerates the catalogs. Review the diff of the catalog source and the generated files, then run `make generate`.

##@ Dependencies

# The Go files of durable/harness that mirror the harness test files of Pi's packages/durable/vitest.store.config.ts include list
# (the files that take a SQLite storage), which Pi re-runs over StoreStorage. See durable/harness/store_variant_support_test.go.
DURABLE_STORE_FILES = harness_after_run_test.go harness_blocked_test.go harness_compaction_test.go harness_continue_test.go \
	harness_conversations_test.go harness_generation_recovery_test.go harness_inbox_test.go harness_input_entries_test.go \
	harness_lifecycle_test.go tool_nested_restart_test.go tool_nested_test.go tool_nested_records_test.go \
	tool_nested_calls_doc_test.go harness_ownership*_test.go harness_read_only_test.go harness_restart_failure_test.go \
	scheduler_indexes_test.go scheduler_retention_test.go scheduler_retention_chains_test.go harness_structured_test.go \
	harness_submissions_test.go harness_task_graph_test.go harness_tasks_recovery_test.go harness_tool_hooks_test.go \
	harness_tools_recovery_test.go harness_tools_recovery_group_commit_test.go harness_turn_limit_test.go harness_view_test.go

.PHONY: any-trap bench bench-aggregate bench-arms bench-base bench-compare bench-harbor bench-local bench-lock-bump bench-lock-verify bench-longhistory bench-overhead bench-reliability bench-report bench-soak bench-startup bench-test build build-env-daemons clean dev docs-drift doctor evals evals-live evals-mutate evals-publish evals-requests evals-test examples-check go-fix-clean help install knowledge-graph lint lint-changed node-runtime npm-dist-e2e npm-dist-test perf-check perf-lint pgo pig profile setup slop slop-check standard-check test test-fixtures test-go-modules test-mcp-conformance test-prereqs test-sdk-conformance test-sdk-go test-sdk-rs test-stress vet

