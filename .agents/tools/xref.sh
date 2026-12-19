#!/bin/bash
# Report exported symbols defined in the given ai/ files that are referenced OUTSIDE those files.
# grep -rn output is "./path/file.go:LINE:COL: content", so exclude by line prefix.
cd /dockerx || exit 1
FILES="$@"
BASE=$(echo $FILES | tr ' ' '\n' | xargs -n1 basename | sed 's/\./\\./g' | paste -sd'|')
PAT="^\./ai/($BASE):"
SYMS=$(grep -hoE '^(func|type|var|const) [A-Z][A-Za-z0-9_]*' $FILES | awk '{print $2}' | sort -u)
for s in $SYMS; do
  n=$(grep -rn "\b$s\b" --include=*.go . 2>/dev/null | grep -vE "$PAT" | grep -v "_test\.go" | wc -l)
  t=$(grep -rn "\b$s\b" --include=*_test.go . 2>/dev/null | grep -vE "$PAT" | wc -l)
  echo "$n|exttests=$t|$s"
done | sort -t'|' -k1,1nr