### Changed
- Dropped Windows support. The tree builds and is released for Linux, macOS and Android (Termux) only: the `_windows.go` files, the `windows` build constraints, the `runtime.GOOS == "windows"` branches and the Win32 path code that had no operating-system dependency are gone, along with `internal/chord/winpipe`, `internal/crossspawn`'s command-shim planner, `internal/noderealpath`'s `path.win32` walk and `internal/yaml12`'s CLDR Windows-zone table.
- `nodepath.Join`, `Resolve`, `IsAbsolute`, `Basename`, `Dirname`, `Relative` and `ToNamespacedPath` are the POSIX flavor unconditionally; `minimatch`'s nocase and `globSync`'s UNC handling follow the host only.
- The npm launcher and release packaging publish `@pi-in-go/pig` platform packages for Linux, macOS and Android only. `pig-acp` release archives are `.tar.gz` for every target.
- `resolvepath.FoldsCase`, `ComparisonKey` and `IsPathWithin` keep their `OverridePlatform` test seam, so the case-folding rules still run on any host; only the host's `runtime.GOOS` read is gone.
- `shellconfig.FirstMatch` no longer takes an existence predicate: `which`'s output is trusted, as it was on every non-Windows host.

### Removed
- `go.mod`'s `godebug winsymlink=0` and its `github.com/Microsoft/go-winio` requirement.
- `bench/evals`'s Windows Job Object meter (`winplat.py`), its report notes and the `WINDOWS.md` recipe.
- The Windows CI scripts, the Windows SBCL toolchain row, the hyperfine Windows asset and the `make windows-zones` target.
