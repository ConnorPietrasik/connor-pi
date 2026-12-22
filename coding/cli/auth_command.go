package cli

// Mirrors upstream packages/coding-agent/src/cli/auth-command.ts: parsing,
// usage, and argument validation for `pig auth check` and `pig auth
// print-api-key`.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Pi-in-Go/PiG/internal/lazyregexp"
	"github.com/Pi-in-Go/PiG/tui/widthx"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// AuthCommandKind mirrors upstream AuthCommandKind.
type AuthCommandKind string

const (
	AuthCommandCheck  AuthCommandKind = "check"
	AuthCommandAPIKey AuthCommandKind = "api_key"
)

// AuthCommand mirrors upstream AuthCommand.
type AuthCommand struct {
	Kind        AuthCommandKind
	Args        []string
	JSON        bool
	Credentials bool
}

// AuthCommandError is a user-facing auth command failure.
type AuthCommandError struct{ Message string }

func (e *AuthCommandError) Error() string { return e.Message }

func authCommandError(format string, args ...any) *AuthCommandError {
	return &AuthCommandError{Message: fmt.Sprintf(format, args...)}
}

var authCommandUsage = map[AuthCommandKind]string{
	AuthCommandCheck:  codingagent.AppName + " auth check --provider <provider> [--json] [--credentials]",
	AuthCommandAPIKey: codingagent.AppName + " auth print-api-key --provider <provider> [--model <model>]",
}

// GetAuthCommandName mirrors upstream getAuthCommandName.
func GetAuthCommandName(kind AuthCommandKind) string {
	switch kind {
	case AuthCommandCheck:
		return "auth check"
	default:
		return "auth print-api-key"
	}
}

// GetAuthCommandUsage mirrors upstream getAuthCommandUsage.
func GetAuthCommandUsage(kind AuthCommandKind) string {
	return authCommandUsage[kind]
}

// IsAuthCommandHelp mirrors upstream isAuthCommandHelp.
func IsAuthCommandHelp(args []string) bool {
	if len(args) == 0 || args[0] != "auth" {
		return false
	}
	return len(args) < 2 || args[1] == "help" || slices.Contains(args, "--help") || slices.Contains(args, "-h")
}

// authCommandHelp is upstream printAuthCommandHelp's text, with PiG's command
// name (D2) where upstream prints the literal `pi`.
const authCommandHelp = `Usage:
  pig auth print-api-key [--provider <provider>] [--model <model>]
  pig auth check [--provider <provider>] [--model <model>] [--json] [--credentials]

Print a provider's resolved API key for external clients, or check that it is ready.
Credentials are stored in ~/.pig/agent/auth.json.

Commands:
  print-api-key           Print the resolved API key
  check                   Print ready, not_ready, or invalid; exit with 0, 1, or 2

Options for print-api-key and check (at least one is required):
  --provider <provider>   Resolve credentials for a provider
  --model <model>         Resolve credentials from a model

Other options:
  --json                  Print the check result as JSON
  --credentials           Emit the credential from check, or include it in JSON output`

// ParseAuthCommand mirrors upstream parseAuthCommand. It returns nil for
// arguments that are not an auth command.
func ParseAuthCommand(args []string) (*AuthCommand, error) {
	if len(args) == 0 || args[0] != "auth" {
		return nil, nil
	}
	var kind AuthCommandKind
	subcommand := ""
	if len(args) > 1 {
		subcommand = args[1]
	}
	switch subcommand {
	case "check":
		kind = AuthCommandCheck
	case "print-api-key":
		kind = AuthCommandAPIKey
	default:
		return nil, authCommandError(`Unknown auth command "%s". Use "%s auth print-api-key" or "%s auth check".`, subcommand, codingagent.AppName, codingagent.AppName)
	}
	command := &AuthCommand{Kind: kind, Args: []string{}}
	for index := 2; index < len(args); index++ {
		arg := args[index]
		if arg == "--json" || arg == "--credentials" {
			if kind != AuthCommandCheck {
				return nil, authCommandError("%s is only supported by auth check", arg)
			}
			switch arg {
			case "--json":
				command.JSON = true
			case "--credentials":
				command.Credentials = true
			}
			continue
		}
		command.Args = append(command.Args, arg)
	}
	return command, nil
}

// AuthCommandTarget is the provider/model pair an auth command resolves.
type AuthCommandTarget struct {
	Provider string
	Model    string
}

// ValidateAuthCommandArgs mirrors upstream validateAuthCommandArgs. The second
// argument, the arguments parsed into flags, is not read: flags record whether
// --api-key was given.
func ValidateAuthCommandArgs(flags Args, _ []string, kind AuthCommandKind) (AuthCommandTarget, error) {
	target := AuthCommandTarget{Provider: widthx.JSTrim(flags.Provider), Model: widthx.JSTrim(flags.Model)}
	if option, ok := firstUnknownFlag(flags); ok {
		return AuthCommandTarget{}, authCommandError(`Unknown option --%s for "%s".`, option, GetAuthCommandName(kind))
	}
	if apiKeyFlagSet(flags) || len(flags.Messages) > 0 || len(flags.FileArgs) > 0 {
		return AuthCommandTarget{}, authCommandError("Auth commands only accept --provider and --model")
	}
	if target.Provider == "" && target.Model == "" {
		if kind == AuthCommandCheck {
			return AuthCommandTarget{}, authCommandError("Auth checks require --provider <provider> or --model <model>")
		}
		return AuthCommandTarget{}, authCommandError("Credential printing requires --provider <provider> or --model <model>")
	}
	return target, nil
}

// firstUnknownFlag returns the first unknown option, the first key of upstream's insertion-ordered unknownFlags map.
func firstUnknownFlag(flags Args) (string, bool) {
	if len(flags.UnknownFlagOrder) == 0 {
		return "", false
	}
	return flags.UnknownFlagOrder[0], true
}

// apiKeyFlagSet reports whether parseArgs gave --api-key a value, which upstream detects as args.apiKey !== undefined even when the value is empty. An --api-key that is the value of another option, as in "--model --api-key", is not the flag.
func apiKeyFlagSet(flags Args) bool { return flags.apiKeySet || flags.APIKey != "" }

// authorizationBearerPattern mirrors upstream /^Bearer\s+(.+)$/iu with
// JavaScript's \s and line-terminator-free `.`.
var authorizationBearerPattern = lazyregexp.New(`(?i)^Bearer[\t\n\v\f\r \x{00a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]+([^\n\r\x{2028}\x{2029}]+)$`)

// GetAuthCredential mirrors upstream getAuthCredential: the resolved API key,
// otherwise the token of an `Authorization: Bearer` header.
func GetAuthCredential(auth *ai.AuthResult) string {
	if auth == nil {
		return ""
	}
	if auth.Auth.APIKey != "" {
		return auth.Auth.APIKey
	}
	for name, value := range auth.Auth.Headers {
		if !strings.EqualFold(name, "authorization") {
			continue
		}
		if value == nil {
			return ""
		}
		if match := authorizationBearerPattern.FindStringSubmatch(*value); match != nil {
			return match[1]
		}
		return ""
	}
	return ""
}