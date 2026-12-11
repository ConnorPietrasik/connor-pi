# Connor Pi

This is my own fork of PiG, meant to cut out all the stuff I don't care about + maybe add some stuff.

## Code and lint policy

Code and interface style:
- Production comments state only current behavior and non-obvious protocol, concurrency, or behavioral invariants. Delete comments that restate code, narrate an implementation pass, or preserve project history.

Go style:
- Use language features available at the module floor. Prefer applicable modern standard-library APIs such as `slices.Sort`, `cmp.Compare`, `maps.Copy`, `slices.Sorted(maps.Keys(m))`, `strings.Cut`, `CutPrefix`, `SplitSeq`, `for i := range n`, `wg.Go`, `min`, and `max`. For a sort with a comparison function, `slices.SortFunc` and `slices.SortStableFunc` compile one more copy of the sort (6 to 27 KB) for each element shape. In code that `cmd/pig` links, call `sortx.Func` and `sortx.Stable` from `internal/sortx` instead: they sort up to 12 (`Func`) or 20 (`Stable`) elements as `slices` does, and a longer slice takes 13 to 68% more CPU. Keep `slices.SortFunc` and `slices.SortStableFunc` where n can be large on a timed path (a keystroke, a frame, a listing, a request body) or the element shape is already linked (strings, pointers, ints), and give the reason in the `sort-instance` entry of `automation/ci/perflint/baseline.toml`: `make perf-lint` fails on a new use without one.
- `go fix -diff ./...` should be empty in the root module and in every maintained nested Go module (`make go-fix-clean` runs it in each).
- When observable behavior changes, update the doc comment in the same commit.
