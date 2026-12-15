#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
set -euo pipefail

# Puts the native tools the test suite needs inside the checkout, so a container
# that keeps this directory and throws the rest of the filesystem away keeps
# them, and writes the shell file that puts them on PATH.
#
# automation/ci/install-dev-tools.sh owns tmux and automation/ci/install-zstd.sh
# owns the zstd that writes every embedded frame. Both need no root, and both
# default to $HOME/.cache, which an ephemeral container loses on every start:
# the tests that drive a terminal fail without tmux and `go generate` fails
# without zstd. This script points both installers at one prefix under the
# checkout, reuses a prefix that already holds the pin, and writes
#
#   <prefix>/env.sh    exports PIG_CACHE_HOME, PIG_ZSTD and PATH
#
# Run it once per container, then source what it wrote:
#
#   automation/dev/local-test-tools.sh
#   source .pig-tools/env.sh
#
# It never uses sudo, writes only under the prefix, and never touches $HOME.
# Pointing PIG_CACHE_HOME at the prefix moves every other cache with it, the Go
# toolchain `make setup` installs among them, so a `make setup` already run
# under $HOME is not found afterwards.
#
# Options:
#   --check          report what the prefix holds and exit; install nothing
#   --prefix=DIR     install here (default $PIG_LOCAL_TOOLS, else <checkout>/.pig-tools)
#   --no-tmux        leave tmux out
#   --no-zstd        leave the zstd out
#
# tmux needs the libevent and ncurses headers. A host without them gets
# everything else and a report of what it skipped, and the terminal tests keep
# failing until it is there.
#   local-test-tools.sh [options]

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
prefix="${PIG_LOCAL_TOOLS:-$root/.pig-tools}"
check=0 want_tmux=1 want_zstd=1
for arg in "$@"; do
	case "$arg" in
	--check) check=1 ;;
	--prefix=*) prefix="${arg#--prefix=}" ;;
	--no-tmux) want_tmux=0 ;;
	--no-zstd) want_zstd=0 ;;
	-h | --help)
		sed -n '4,/^set -euo pipefail/p' "${BASH_SOURCE[0]}" | sed -e '$d' -e 's/^# \{0,1\}//'
		exit 0
		;;
	*)
		echo "local-test-tools.sh: unknown option: $arg (try --help)" >&2
		exit 2
		;;
	esac
done

# The installers keep their own pin check and write under PIG_CACHE_HOME, so
# this prefix's cache holds their trees, their builds and the downloads they
# verify against the lock.
cache="$prefix/cache"
export PIG_CACHE_HOME="$cache"
export FETCH_CACHE_DIR="${FETCH_CACHE_DIR:-$cache/downloads}"
mkdir -p "$cache" "$FETCH_CACHE_DIR"

# installed <cache directory> <binary> prints the executable this prefix holds,
# or nothing when it holds none.
installed() {
	local candidate
	for candidate in "$cache/$1"/*/bin/"$2"; do
		if [ -x "$candidate" ]; then
			echo "$candidate"
			return 0
		fi
	done
	return 1
}

# report <name> <path> <version flag>
report() {
	local version=""
	if [ -n "$2" ] && [ -x "$2" ]; then
		version="$("$2" "$3" 2>/dev/null | head -n 1)"
	fi
	if [ -n "$version" ]; then
		echo "$1: $2 ($version)"
	else
		echo "$1: missing; run automation/dev/local-test-tools.sh"
	fi
}

tmux_bin="" zstd_bin=""
((want_tmux)) && tmux_bin=$(installed pig-dev-tools tmux || true)
((want_zstd)) && zstd_bin=$(installed pig-zstd zstd || true)

if ((check)); then
	((want_tmux)) && report tmux "$tmux_bin" -V
	((want_zstd)) && report zstd "$zstd_bin" --version
	exit 0
fi

if [ -z "$tmux_bin" ] && ((want_tmux)); then
	echo "local-test-tools.sh: building tmux into $prefix"
	# The installer prints the prefix it filled on its last line; its diagnostics
	# go to stderr and reach the terminal.
	tmux_bin="$("$root/automation/ci/install-dev-tools.sh" --tmux | tail -n 1)/bin/tmux"
fi
if [ -z "$zstd_bin" ] && ((want_zstd)); then
	echo "local-test-tools.sh: building the pinned zstd into $prefix"
	zstd_bin="$("$root/automation/ci/install-zstd.sh" | tail -n 1)"
fi

bins=()
for tool in "$tmux_bin" "$zstd_bin"; do
	[ -n "$tool" ] && [ -x "$tool" ] || { echo "local-test-tools.sh: the install left no $tool" >&2; exit 1; }
	bins+=("$(dirname "$tool")")
done

{
	echo "# Written by automation/dev/local-test-tools.sh. Source it from your shell:"
	echo "#   source $prefix/env.sh"
	printf 'export PIG_LOCAL_TOOLS=%q\n' "$prefix"
	printf 'export PIG_CACHE_HOME=%q\n' "$cache"
	printf 'export FETCH_CACHE_DIR=%q\n' "$FETCH_CACHE_DIR"
	[ -z "$zstd_bin" ] || printf 'export PIG_ZSTD=%q\n' "$zstd_bin"
	joined=$(
		IFS=:
		echo "${bins[*]}"
	)
	printf "export PATH=%q:\$PATH\n" "$joined"
} >"$prefix/env.sh"

echo "local-test-tools.sh: wrote $prefix/env.sh"
echo "  source $prefix/env.sh"