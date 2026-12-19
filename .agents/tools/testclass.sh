#!/bin/bash
# For each candidate test file, count references to symbols defined in the source files being cut.
cd /dockerx || exit 1
SRC="ai/githubcopilot.go ai/copilot_verification_uri.go ai/github_copilot_filter.go"
# exported+unexported top-level symbols defined in the cut sources
SYMS=$(grep -hoE '^(func|type|var|const) [a-zA-Z][A-Za-z0-9_]*' $SRC | awk '{print $2}' | sort -u)
for f in "$@"; do
  hits=0; names=""
  for s in $SYMS; do
    n=$(grep -c "\b$s\b" "$f" 2>/dev/null)
    if [ "$n" -gt 0 ]; then hits=$((hits+n)); names="$names $s"; fi
  done
  echo "$hits  $(basename $f)  ->$names"
done | sort -n