### Changed
- The built-in tool set is now exactly `read`, `bash`, `edit`, `write`, `grep`, `find` and `ls`. `read`, `bash`, `edit` and `write` are on by default; `grep`, `find` and `ls` are off by default.
- `powershell` is no longer in the Piglet `strip.tools` list, in `pig piglet schema` or in the docs' built-in tool tables.
- Windows Subsystem for Linux is no longer supported. Nothing detects it any more.
- `codingagent.IsWSL` and `codingagent.CheckWindowsManagedInstallFromWSL` are gone, as is `codingagent.SetSelfUpdateExecutableForTest`, the test seam that guard used. `pig update self` no longer refuses to update a Windows managed installation reached from WSL; that check existed only for that case.
- Clipboard: the `wslpath` plus `powershell.exe` bridges are gone. Pasting an image no longer reads the Windows clipboard, and copying text no longer writes the Windows clipboard. A headless WSL session now behaves like any other headless Linux session and reaches the terminal clipboard through OSC 52.
- The git branch watcher no longer polls `HEAD` every second for a repository on a Windows mount.
- The `tui` package's `linuxWsl` default-key column is gone. Windows default keys now apply on native Windows only. `tui.UseWindowsKeybindings` and `tui.KeybindingPlatformFor` no longer take an environment; each takes just the GOOS string. `tui.PlatformKeys` lost its `LinuxWSL` field, and `tui.KeybindingPlatformLinuxWSL` is gone. The keybindings documentation's platform table lost its WSL column.

### Removed
- The `powershell` tool: its definition, its result events and its configuration. It was opt-in on every platform and only meaningful on Windows.
- From package `internal/codingagent/tools`: `PowerShellTool`, `CreatePowerShellTool`, `PowerShellToolOptions`, `ToolsOptions.Powershell`, `PowerShellSpawnContext`, `PowerShellSpawnHook`, `PowerShellOperations`, `NewLocalPowerShellOperations`, `CreateLocalPowerShellOperations`, `GetPowerShellConfig`, `PowerShellArgs`, `PowerShellPromptSnippet`.
- From package `coding/extension`: `PowerShellToolResultEvent`, `PowerShellToolDetails`, `PowerShellToolInput`, `IsPowerShellToolResult`.
- From package `coding`: `CreatePowerShellToolDefinition`.
- From package `durable/tools`: `CreatePowerShellTool`, `PowerShellToolInput`, `PowerShellToolOptions`.
- From module `extensions/sdk` (the separate extension SDK module): `CreatePowerShellTool`, `CreatePowerShellToolDefinition`, `CreateLocalPowerShellOperations`, `IsPowerShellToolResult`, `ToolsOptions.Powershell`.
- `tools.BuiltinToolActive` and `tools.SelectBuiltinTools` no longer take an `allowed` parameter. That opt-in built-in mechanism existed only for the powershell tool. `AllowedTools` itself is unchanged.
