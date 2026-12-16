// Package shellconfig resolves the bash shell PiG runs commands through,
// mirroring upstream packages/coding-agent/src/utils/shell.ts getShellConfig
// and getBashShellConfig. Upstream never consults $SHELL: commands use bash
// syntax, so a login shell such as zsh or fish is not a substitute.
package shellconfig

// CommandEnvVar is the environment variable that carries the command when
// Config.CommandTransport is "env" (mirrors upstream SHELL_COMMAND_ENV_VAR, Pi 4b9d057f0, #12369).
const CommandEnvVar = "PI_BASH_COMMAND"

// Config is the resolved shell binary and its leading arguments. How the command
// reaches the shell is governed by CommandTransport: "" / "argv" appends it to Args,
// "stdin" writes it to stdin, and "env" passes it in CommandEnvVar.
type Config struct {
	Path string
	Args []string
	// CommandTransport mirrors upstream ShellConfig.commandTransport: "argv" (or empty),
	// "stdin" (legacy WSL bash.exe), or "env" (Windows bash.exe/bash builds, #12369).
	CommandTransport string
}

// ForBash mirrors upstream getBashShellConfig: the command follows -c.
//
// Ports packages/coding-agent/src/utils/shell.ts (getBashShellConfig, Pi 4b9d057f0, #12369).
func ForBash(shell string) Config {
	return Config{Path: shell, Args: []string{"-c"}}
}
