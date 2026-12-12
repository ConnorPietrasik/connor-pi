#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
set -euo pipefail

# Installs the native test tools into PREFIX for a host that has no root and no apt: tmux, built from the pinned release
# source, and on Arch, Xvfb and xclip unpacked from the pinned pool archives named by the arch-pkg rows.
# automation/ci/install-native-test-packages.sh owns the same tools for a Debian runner and installs them with apt; this
# script is for everywhere else and writes only under PREFIX, so it needs no package manager and no privilege.
#
# SBCL is not duplicated here: --sbcl runs automation/ci/install-sbcl.sh, which owns the pinned SBCL and its digests.
#
# Xvfb execs /usr/bin/xkbcomp by absolute path, which no unprivileged install can supply. pig-xvfb writes around that: it
# runs a command in a private mount namespace (unshare -r --map-root-user --mount, which an unprivileged host allows) whose
# /usr/bin is a copy of the system one plus this prefix's Xvfb and xkbcomp, and whose LD_LIBRARY_PATH points at the prefix.
# The X11 clipboard tests pass under it and fail without it ("process readiness: EOF"):
#   pig-xvfb go test ./internal/nativeplatform/
# Run the rest of the suite outside it. Inside the namespace the caller's uid maps to root, so a test that reads the uid or
# the group list would see an answer the host does not give.
#
# tmux needs the libevent and ncurses headers; a host without them keeps everything else and reports what it skipped. Xvfb
# reads its keymap database from /usr/share/X11/xkb, which no archive here supplies.
#
# Every download is checked against its lock digest before it is used; nothing is piped to a shell. A prefix that already
# holds this pin is reused. --record prints toolchains.lock rows for the arch-pkg archives it fetched, because the pool
# keeps one build of a package and drops it when the next one lands. Prints the prefix on the last line.
#   install-dev-tools.sh [PREFIX] [--tmux] [--xvfb] [--sbcl] [--record]

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
here="$(dirname "${BASH_SOURCE[0]}")"
lock="$root/automation/dev/toolchains.lock"

want_tmux=1
want_xvfb=1
want_sbcl=0
record=0
prefix=""
for arg in "$@"; do
  case "$arg" in
  --tmux) want_tmux=1; want_xvfb=0 ;;
  --xvfb) want_tmux=0; want_xvfb=1 ;;
  --sbcl) want_sbcl=1 ;;
  --record) record=1 ;;
  --*) echo "install-dev-tools.sh: unknown option $arg" >&2; exit 2 ;;
  *) prefix="$arg" ;;
  esac
done

rows() { awk -F'\t' -v t="$1" '!/^#/ && NF==7 && $1==t {print; exit}' "$lock"; }
all_rows() { awk -F'\t' -v t="$1" '!/^#/ && NF==7 && $1==t {print}' "$lock"; }
sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d' ' -f1; else shasum -a 256 "$1" | cut -d' ' -f1; fi
}
sha256_stdin() { if command -v sha256sum >/dev/null 2>&1; then sha256sum; else shasum -a 256; fi; }

pin=$(all_rows tmux-source; all_rows arch-pkg)
if [ -z "$pin" ]; then
  echo "install-dev-tools.sh: toolchains.lock has no tmux-source or arch-pkg row" >&2
  exit 1
fi
pin=$(printf '%s\n' "$pin" | sha256_stdin | cut -c1-16)
prefix=${prefix:-${PIG_CACHE_HOME:-${XDG_CACHE_HOME:-$HOME/.cache}}/pig-dev-tools/$pin}

if [ "$want_sbcl" = 1 ]; then
  "$here/install-sbcl.sh" >/dev/null
  echo "install-dev-tools.sh: SBCL comes from automation/ci/install-sbcl.sh" >&2
fi

if [ -f "$prefix/.pin" ] && [ "$(cat "$prefix/.pin")" = "$pin" ]; then
  echo "$prefix"
  exit 0
fi

mkdir -p "$prefix"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
skipped=()

build_tmux() {
  local row version url digest
  row=$(rows tmux-source) || true
  [ -n "$row" ] || {
    skipped+=("tmux: no tmux-source row")
    return
  }
  version=$(cut -f2 <<<"$row")
  url=$(cut -f6 <<<"$row")
  digest=$(cut -f7 <<<"$row")
  if [ ! -f /usr/include/event2/event.h ] || [ ! -f /usr/include/ncurses.h ]; then
    skipped+=("tmux $version: no libevent or ncurses header")
    return
  fi
  if ! command -v make >/dev/null 2>&1 || ! command -v cc >/dev/null 2>&1; then
    skipped+=("tmux $version: no make or C compiler")
    return
  fi
  "$here/fetch-pinned.sh" "$digest" "$work/tmux.tar.gz" "$url" >&2
  mkdir "$work/tmux"
  tar -xzf "$work/tmux.tar.gz" -C "$work/tmux" --strip-components=1
  (
    cd "$work/tmux"
    ./configure --prefix="$prefix" --disable-etcdir >"$work/tmux-configure.log" 2>&1 || {
      tail -20 "$work/tmux-configure.log" >&2
      return 1
    }
    make -j"$(getconf _NPROCS 2>/dev/null || echo 4)" >"$work/tmux-make.log" 2>&1 || {
      tail -20 "$work/tmux-make.log" >&2
      return 1
    }
    make install >>"$work/tmux-make.log" 2>&1
  ) || {
    skipped+=("tmux $version: the build failed")
    return
  }
  "$prefix/bin/tmux" -V | grep -q " $version" || {
    skipped+=("tmux: the build is not $version")
    return
  }
  echo "install-dev-tools.sh: built tmux $version" >&2
}

install_arch_packages() {
  local list
  list=$(all_rows arch-pkg)
  [ -n "$list" ] || {
    skipped+=("Xvfb and xclip: no arch-pkg row")
    return
  }
  if ! tar --help 2>&1 | grep -q -- '--zstd'; then
    skipped+=("Xvfb and xclip: this tar cannot read a zstandard archive")
    return
  fi
  while IFS=$'\t' read -r tool name os arch host url digest; do
    [ "$os" = "$(uname -s | tr '[:upper:]' '[:lower:]')" ] || {
      skipped+=("$name: pinned for $os, host is $(uname -s)")
      continue
    }
    local file="$work/$name.pkg.tar.zst"
    curl -fsSL --retry 3 -o "$file" "$url" || {
      skipped+=("$name: $url could not be downloaded (the pool drops a build when the next one lands)")
      continue
    }
    local actual
    actual=$(sha256_file "$file")
    if [ "$actual" != "$digest" ]; then
      skipped+=("$name: sha256 $actual, pinned $digest")
      continue
    fi
    tar --zstd -xf "$file" -C "$prefix"
    if [ "$record" = 1 ]; then
      printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\n' "$tool" "${name%.pkg.tar.zst}" "$os" "$arch" "$host" "$url" "$digest"
    fi
  done <<<"$list"
  [ -x "$prefix/usr/bin/Xvfb" ] || {
    skipped+=("Xvfb: no archive produced $prefix/usr/bin/Xvfb")
    return
  }
  [ -d /usr/share/X11/xkb ] ||
    skipped+=("Xvfb: no keymap database at /usr/share/X11/xkb, so it cannot start a keyboard (install xkeyboard-config)")
  echo "install-dev-tools.sh: unpacked Xvfb and xclip into $prefix" >&2
}

write_shim() {
  [ -x "$prefix/usr/bin/Xvfb" ] || return 0
  mkdir -p "$prefix/bin"
  cat >"$prefix/bin/pig-xvfb" <<SH
#!/usr/bin/env bash
# Runs a command in a private mount namespace whose /usr/bin carries the pinned Xvfb and xkbcomp. Xvfb execs
# /usr/bin/xkbcomp by absolute path, which an unprivileged install cannot write, so the namespace supplies it.
# The uid maps to root inside, so run only the tests that need a display under this.
set -euo pipefail
prefix="$prefix"
farm="\$prefix/xvfb-root/$pin"
if [ ! -e "\$farm/usr/bin/xkbcomp" ]; then
  rm -rf "\$farm"
  mkdir -p "\$farm/usr/bin"
  cp -a /usr/bin/. "\$farm/usr/bin/"
  cp -a "$prefix/usr/bin/." "\$farm/usr/bin/"
fi
exec unshare -r --map-root-user --mount sh -c '
  mount --bind "\$1/usr/bin" /usr/bin
  export PATH="$prefix/usr/bin:\$PATH"
  export LD_LIBRARY_PATH="$prefix/usr/lib\${LD_LIBRARY_PATH:+:\$LD_LIBRARY_PATH}"
  shift
  exec "\$@"
' pig-xvfb "\$farm" "\$@"
SH
  chmod 0755 "$prefix/bin/pig-xvfb"
}

[ "$want_tmux" = 1 ] && build_tmux
[ "$want_xvfb" = 1 ] && install_arch_packages
write_shim

if [ -f "$prefix/bin/tmux" ] || [ -x "$prefix/usr/bin/Xvfb" ]; then
  printf '%s' "$pin" >"$prefix/.pin"
fi

for s in ${skipped+"${skipped[@]}"}; do
  echo "install-dev-tools.sh: skipped $s" >&2
done
if [ "${#skipped[@]}" -gt 0 ] && [ ! -f "$prefix/bin/tmux" ] && [ ! -x "$prefix/usr/bin/Xvfb" ]; then
  echo "install-dev-tools.sh: nothing installed" >&2
  exit 1
fi
echo "$prefix"