#!/usr/bin/env python3
"""Delete whole top-level Go declarations (with their preceding doc comment) by name.

Uses brace matching from the opening { so it never corrupts a file the way a
line-range or regex cut can.
"""
import re
import sys


def find_decl(src: str, name: str):
    """Return (start, end) byte offsets of the top-level decl named `name`."""
    # Method or func
    pats = [
        r"^func " + re.escape(name) + r"\(",
        r"^func \([^)]*\) " + re.escape(name) + r"\(",
        r"^type " + re.escape(name) + r"\b",
        r"^var " + re.escape(name) + r"\b",
        r"^const " + re.escape(name) + r"\b",
    ]
    start = None
    for p in pats:
        m = re.search(p, src, re.M)
        if m:
            start = m.start()
            break
    if start is None:
        return None

    # Walk back over an immediately preceding doc comment block.
    lines = src[:start].split("\n")
    cut = len(src[:start])
    i = len(lines) - 1
    # lines[-1] is whatever follows the decl start on its own line (should be empty)
    j = i
    while j >= 0:
        s = lines[j]
        if s.startswith("//") or s.strip() == "":
            if s.strip() == "" and not (j < i and lines[j].strip() == ""):
                # allow one blank only if the previous non-blank is a comment
                if j == len(lines) - 1:
                    j -= 1
                    continue
                if j + 1 < len(lines) and lines[j + 1].startswith("//"):
                    j -= 1
                    continue
            if s.startswith("//"):
                j -= 1
                continue
            break
        break
    doc_start = None
    # recompute: gather contiguous comment lines directly above (no blank gap)
    k = len(lines) - 1
    if k >= 0 and lines[k].strip() == "":
        k -= 1
    while k >= 0 and lines[k].startswith("//"):
        k -= 1
    if k != len(lines) - 2:
        # a comment block sits directly above
        doc_start = sum(len(x) + 1 for x in lines[: k + 1])

    begin = doc_start if doc_start is not None else start

    # Find end via brace matching (skip braces in strings/runes/comments crudely).
    brace_start = src.find("{", start)
    if brace_start == -1:
        # single-line decl (e.g. type alias or one-line func) - end at newline
        end = src.find("\n", start) + 1
        return (begin, end)
    depth = 0
    idx = brace_start
    in_str = None
    in_comment = None
    while idx < len(src):
        c = src[idx]
        nxt = src[idx + 1] if idx + 1 < len(src) else ""
        if in_comment == "line":
            if c == "\n":
                in_comment = None
            idx += 1
            continue
        if in_comment == "block":
            if c == "*" and nxt == "/":
                in_comment = None
                idx += 2
                continue
            idx += 1
            continue
        if in_str:
            if c == "\\":
                idx += 2
                continue
            if c == in_str:
                in_str = None
            idx += 1
            continue
        if c == "/" and nxt == "/":
            in_comment = "line"
            idx += 2
            continue
        if c == "/" and nxt == "*":
            in_comment = "block"
            idx += 2
            continue
        if c in ('"', "'", "`"):
            in_str = c
            idx += 1
            continue
        if c == "{":
            depth += 1
        elif c == "}":
            depth -= 1
            if depth == 0:
                end = idx + 1
                # consume trailing newline
                if end < len(src) and src[end] == "\n":
                    end += 1
                return (begin, end)
        idx += 1
    raise SystemExit(f"unbalanced braces for {name}")


def main():
    path = sys.argv[1]
    names = sys.argv[2:]
    src = open(path).read()
    removed = []
    for name in names:
        r = find_decl(src, name)
        if r is None:
            print(f"  !! not found: {name}", file=sys.stderr)
            continue
        s, e = r
        snippet = src[s:e]
        src = src[:s] + src[e:]
        removed.append((name, len(snippet.split("\n")) - 1))
    open(path, "w").write(src)
    for name, n in removed:
        print(f"  removed {name} ({n} lines)")


if __name__ == "__main__":
    main()