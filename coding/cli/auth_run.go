package cli

// Ports packages/coding-agent/src/main.ts runAuthCommand: the `auth` command
// dispatch, its output, and its exit codes.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

const credentialPrintTimeout = 15 * time.Second // upstream: coding-agent/src/main.ts:resolveCredentialForPrint

// authRunEnv is the process state runAuthCommand reads.
type authRunEnv struct {
	// ctx is the process lifetime the commands derive from; the entry point supplies it.
	ctx            context.Context
	stdout, stderr io.Writer
	agentDir       string
	color          bool
}

func authJSONPath(agentDir string) string { return filepath.Join(agentDir, "auth.json") }

// runAuthCommand handles `pig auth ...`. It returns -1 for other commands,
// otherwise the process exit code.
func runAuthCommand(args []string) int {
	// Only `pig auth` needs the agent directory; any other command (`pig --version` included) must not fail on it.
	if len(args) == 0 || args[0] != "auth" {
		return -1
	}
	return runAuthCommandWith(args, authRunEnv{
		ctx:      context.Background(), //portlint:allow ctxbackground `pig auth` is a process entry point with no caller context; Pi's main.ts runs these commands with no AbortSignal of its own
		stdout:   os.Stdout,
		stderr:   os.Stderr,
		agentDir: agentDirForModel(),
		color:    chalkStdoutColor(),
	})
}

func (env authRunEnv) red(text string) string {
	if !env.color {
		return text
	}
	return codingagent.ChalkApply("\x1b[31m", "\x1b[39m", text)
}

func (env authRunEnv) dim(text string) string {
	if !env.color {
		return text
	}
	return codingagent.ChalkApply("\x1b[2m", "\x1b[22m", text)
}

func (env authRunEnv) printError(message string) {
	writeCLIError(env.stderr, message, env.color)
}

func authErrorMessage(err error, fallback string) string {
	if commandErr, ok := errors.AsType[*AuthCommandError](err); ok {
		return commandErr.Message
	}
	return fallback
}

func runAuthCommandWith(args []string, env authRunEnv) int {
	if IsAuthCommandHelp(args) {
		_, _ = fmt.Fprintln(env.stdout, authCommandHelp)
		return 0
	}
	command, err := ParseAuthCommand(args)
	if err != nil {
		env.printError(authErrorMessage(err, "Failed to parse auth command"))
		return 1
	}
	if command == nil {
		return -1
	}
	flags := parseArgs(command.Args)
	if option, ok := firstUnknownFlag(flags); ok {
		_, _ = fmt.Fprintln(env.stderr, env.red(fmt.Sprintf(`Unknown option --%s for "%s".`, option, GetAuthCommandName(command.Kind))))
		_, _ = fmt.Fprintln(env.stderr, env.dim(fmt.Sprintf(`Use "%s --help" or "%s".`, codingagent.AppName, GetAuthCommandUsage(command.Kind))))
		return 1
	}
	code, err := runParsedAuthCommand(command, flags, env)
	if err != nil {
		env.printError(authErrorMessage(err, "Failed to resolve credential"))
		if command.Kind == AuthCommandCheck {
			return 2
		}
		return 1
	}
	return code
}




func runParsedAuthCommand(command *AuthCommand, flags Args, env authRunEnv) (int, error) {
	if len(flags.Diagnostics) > 0 {
		messages := make([]string, len(flags.Diagnostics))
		for index, diagnostic := range flags.Diagnostics {
			messages[index] = diagnostic.Message
		}
		return 0, &AuthCommandError{Message: strings.Join(messages, "\n")}
	}
	if command.Kind != AuthCommandCheck {
		ctx, cancel := context.WithTimeout(env.ctx, credentialPrintTimeout)
		defer cancel()
		runtime, err := createCredentialPrintRuntime(ctx, env.agentDir)
		if err != nil {
			return 0, err
		}
		credential, err := ResolveCredentialForPrint(ctx, flags, command.Args, runtime)
		if err != nil {
			return 0, err
		}
		_, err = io.WriteString(env.stdout, credential+"\n")
		return 0, err
	}
	target, err := ValidateAuthCommandArgs(flags, command.Args, command.Kind)
	if err != nil {
		return 0, err
	}
	result, credential := runAuthCheck(command, flags, target, env.agentDir)
	output := string(result.Status)
	if command.JSON {
		output, err = authCheckJSON(result, credential)
		if err != nil {
			return 0, err
		}
	} else if credential != "" {
		output = credential
	}
	if _, err := io.WriteString(env.stdout, output+"\n"); err != nil {
		return 0, err
	}
	switch result.Status {
	case AuthCheckReady:
		return 0, nil
	case AuthCheckNotReady:
		return 1, nil
	default:
		return 2, nil
	}
}

// runAuthCheck runs the check and, with --credentials, reads the credential.
// Any failure after argument validation reports the invalid state.
func runAuthCheck(command *AuthCommand, flags Args, target AuthCommandTarget, agentDir string) (AuthCheckResult, string) {
	ctx := context.Background()
	invalid := func() (AuthCheckResult, string) {
		provider := target.Provider
		if provider == "" {
			provider = target.Model
		}
		return AuthCheckResult{Status: AuthCheckInvalid, Provider: provider, Reason: AuthCheckInvalidState}, ""
	}
	store, err := ai.NewAuthStorage(authJSONPath(agentDir))
	if err != nil {
		return invalid()
	}
	credentials := ai.CredentialStore(store)
	runtime, err := CreateAuthCheckModelRuntime(ctx, credentials, agentDir)
	if err != nil {
		return invalid()
	}
	result, err := CheckProviderAuth(ctx, flags, command.Args, runtime)
	if err != nil {
		return invalid()
	}
	if !command.Credentials || result.Status != AuthCheckReady {
		return result, ""
	}
	credential, err := GetProviderCredential(ctx, result.Provider, runtime)
	if err != nil {
		return invalid()
	}
	if credential == "" {
		return AuthCheckResult{Status: AuthCheckNotReady, Provider: result.Provider, Reason: AuthCheckCredentialNotAvailable}, ""
	}
	return result, credential
}

// authCheckJSON mirrors JSON.stringify({...result, credentials}) without
// HTML escaping.
func authCheckJSON(result AuthCheckResult, credential string) (string, error) {
	payload := struct {
		AuthCheckResult
		Credentials string `json:"credentials,omitempty"`
	}{result, credential}
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(payload); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buffer.String(), "\n"), nil
}
