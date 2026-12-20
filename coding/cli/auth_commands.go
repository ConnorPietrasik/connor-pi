package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/jsnumber"
)

type loginCommand string

const (
	authLogin  loginCommand = "login"
	authLogout loginCommand = "logout"
)

type loginCLIOptions struct {
	command  loginCommand
	provider string
	help     bool
	list     bool
	json     bool
	noInput  bool
	invalid  string
}

func parseLoginCommand(args []string) (*loginCLIOptions, bool) {
	if len(args) == 0 {
		return nil, false
	}
	switch args[0] {
	case "login", "logout":
	default:
		return nil, false
	}
	opts := &loginCLIOptions{command: loginCommand(args[0])}
	for _, arg := range args[1:] {
		switch arg {
		case "-h", "--help":
			opts.help = true
		case "--list":
			opts.list = true
		case "--json":
			opts.json = true
		case "--no-input":
			opts.noInput = true
		default:
			if strings.HasPrefix(arg, "-") || opts.provider != "" {
				opts.invalid = arg
				continue
			}
			opts.provider = arg
		}
	}
	return opts, true
}

// runLoginCommand runs `pig login` or `pig logout`, or reports -1 for another command. One signal source serves the whole command, as the abort
// signal of Pi's `pi auth login` does: the first SIGINT, SIGTERM or SIGHUP cancels the context every step runs under (the registry's extension
// processes, the provider's login, a blocked prompt), and once that cleanup is done the process ends by the signal itself, as a Node process
// running pi-ai's cli.ts does and as `pig login <provider>` always did, with nothing printed and nothing written.
func runLoginCommand(args []string) int {
	opts, ok := parseLoginCommand(args)
	if !ok {
		return -1
	}
	signals := notifyCommandSignals(context.Background(), commandTerminationSignals()...) //portlint:allow ctxbackground `pig login` and `pig logout` are a process entry point with no caller context: this is the root every step of the command runs under; Pi's cli.ts has no AbortSignal of its own
	code := runLoginOptions(signals.ctx, opts)
	if sig, fired := signals.Fired(); fired {
		exitProcessBySignal(sig)
	}
	signals.Stop()
	return code
}

// loginError prints a failure of the login or logout command, unless ctx has ended: a signal ended the command, and Node's default for it prints nothing.
func loginError(ctx context.Context, args ...any) {
	if ctx.Err() == nil {
		fmt.Fprintln(os.Stderr, args...)
	}
}

// runLoginOptions runs the parsed command under ctx, which a signal cancels.
func runLoginOptions(ctx context.Context, opts *loginCLIOptions) int {
	if opts.invalid != "" || (opts.list && opts.command != authLogin) || (opts.list && opts.provider != "") {
		fmt.Fprintf(os.Stderr, "Usage: pig %s [provider] [--list] [--json] [--no-input]\n", opts.command)
		return 2
	}
	if opts.help {
		printLoginCommandHelp(opts.command)
		return 0
	}
	if opts.command == authLogin && opts.list {
		return listAuthTargets(opts.json, agentDirFromCwd())
	}
	if opts.noInput && opts.provider == "" {
		fmt.Fprintf(os.Stderr, "pig %s: --no-input requires an explicit provider; use `pig login --list --json` to discover targets\n", opts.command)
		return 2
	}
	agentDir := codingagent.AgentDir()
	authPath := filepath.Join(agentDir, "auth.json")

	switch opts.command {
	case authLogin:
		providerID, err := resolveLoginProviderID(ctx, opts.provider, agentDir)
		if err != nil {
			loginError(ctx, "Error:", err)
			return 1
		}
		if opts.noInput {
			fmt.Fprintf(os.Stderr, "pig login: --no-input requires an API key from the environment or models.json; use `pig login %s` interactively to enter one\n", providerID)
			return 2
		}
		fmt.Printf("Enter API key for %s: ", providerID)
		key, err := readLineContext(ctx, os.Stdin)
		if err != nil {
			loginError(ctx, "Error:", err)
			return 1
		}
		if key == "" {
			fmt.Fprintf(os.Stderr, "pig login: empty API key\n")
			return 1
		}
		if _, statErr := os.Stat(authPath); statErr == nil {
			if err = os.Chmod(authPath, 0o600); err != nil {
				loginError(ctx, "Error:", err)
				return 1
			}
		}
		store, openErr := ai.NewAuthStorage(authPath)
		if openErr != nil {
			printCLIError("%v", openErr)
			return 1
		}
		credential := ai.Credential{Type: ai.CredentialAPIKey, Key: key}
		if _, err := store.Modify(ctx, providerID, func(*ai.Credential) (*ai.Credential, error) { return &credential, nil }); err != nil {
			loginError(ctx, "Error:", err)
			return 1
		}
		fmt.Printf("\nCredentials saved to auth.json\n")
		return 0
	case authLogout:
		store, err := ai.NewAuthStorage(authPath)
		if err != nil {
			printCLIError("%v", err)
			return 1
		}
		providerID, err := resolveLogoutProvider(ctx, store, opts.provider)
		if err != nil {
			loginError(ctx, err)
			return 1
		}
		if err := store.Delete(ctx, providerID); err != nil {
			loginError(ctx, "Error:", err)
			return 1
		}
		fmt.Printf("Logged out from %s. Credentials removed from auth.json\n", providerID)
		return 0
	default:
		return -1
	}
}

// authTargetItem is one provider a login can store an API key for.
type authTargetItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type authTargetListOutput struct {
	Targets []authTargetItem `json:"targets"`
}

func agentDirFromCwd() string { return codingagent.AgentDir() }

// loginProviderIDs lists the providers declared in models.json under agentDir.
func loginProviderIDs(ctx context.Context, agentDir string) []string {
	runtime, err := codingagent.NewRequestAuthRuntime(ctx, codingagent.RequestAuthRuntimeOptions{
		AgentDir:    agentDir,
		ModelsStore: ai.NewInMemoryModelsStore(),
	})
	if err != nil {
		return nil
	}
	var ids []string
	for _, provider := range runtime.GetProviders() {
		ids = append(ids, provider.ID)
	}
	slices.Sort(ids)
	return ids
}

func listAuthTargets(jsonMode bool, agentDir string) int {
	targets := make([]authTargetItem, 0)
	for _, id := range loginProviderIDs(context.Background(), agentDir) {
		targets = append(targets, authTargetItem{ID: id, Name: id})
	}
	if jsonMode {
		data, err := json.Marshal(authTargetListOutput{Targets: targets})
		if err != nil {
			fmt.Fprintln(os.Stderr, "pig login --list: encode JSON:", err)
			return 1
		}
		fmt.Println(string(data))
		return 0
	}
	if len(targets) == 0 {
		fmt.Println("No providers declared in models.json.")
		return 0
	}
	fmt.Println("Providers:")
	for _, target := range targets {
		fmt.Printf("  %s\n", target.ID)
	}
	return 0
}

func printLoginCommandHelp(cmd loginCommand) {
	switch cmd {
	case authLogin:
		fmt.Print("Usage:\n  pig login [provider] [--no-input]\n  pig login --list [--json]\n\nStore an API key for a provider in auth.json.\n\nExamples:\n  pig login --list --json\n  pig login\n")
	case authLogout:
		fmt.Print("Usage:\n  pig logout [provider]\n\nRemove stored credentials from auth.json.\n\nExamples:\n  pig logout\n")
	}
}

func resolveLoginProviderID(ctx context.Context, input, agentDir string) (string, error) {
	if input != "" {
		return input, nil
	}
	targets := loginProviderIDs(ctx, agentDir)
	if len(targets) == 0 {
		return "", fmt.Errorf("no providers declared in models.json; declare one, then run `pig login <provider>`")
	}
	fmt.Println("Select a provider:")
	fmt.Println()
	for i, id := range targets {
		fmt.Printf("  %d. %s\n", i+1, id)
	}
	fmt.Println()
	fmt.Printf("Enter number (1-%d): ", len(targets))
	line, err := readLineContext(ctx, os.Stdin)
	if err != nil {
		return "", err
	}
	idx, ok := menuChoice(line, len(targets))
	if !ok {
		return "", fmt.Errorf("Invalid selection")
	}
	return targets[idx-1], nil
}

func resolveLogoutProvider(ctx context.Context, store *ai.AuthStorage, input string) (string, error) {
	if input != "" {
		return input, nil
	}
	creds, err := store.Load()
	if err != nil {
		return "", err
	}
	var providers []string
	for id := range creds {
		providers = append(providers, id)
	}
	slices.Sort(providers)
	if len(providers) == 0 {
		return "", fmt.Errorf("No providers logged in.")
	}
	if len(providers) == 1 {
		return providers[0], nil
	}
	fmt.Println("Select a provider to logout:")
	fmt.Println()
	for i, provider := range providers {
		fmt.Printf("  %d. %s\n", i+1, provider)
	}
	fmt.Println()
	fmt.Printf("Enter number (1-%d): ", len(providers))
	line, err := readLineContext(ctx, os.Stdin)
	if err != nil {
		return "", err
	}
	idx, ok := menuChoice(line, len(providers))
	if !ok {
		return "", fmt.Errorf("Invalid selection")
	}
	return providers[idx-1], nil
}

// menuChoice is the 1-based choice a numbered menu answer names, as Pi reads it: Number.parseInt(answer, 10) - 1 indexes the list (cli.ts), so
// the leading digits after JavaScript whitespace and an optional sign count and whatever follows them is ignored, and an answer outside 1..count
// (or with no digits) names nothing.
func menuChoice(answer string, count int) (int, bool) {
	n := jsnumber.ParseInt(answer)
	if !(n >= 1 && n <= float64(count)) { // NaN fails both comparisons
		return 0, false
	}
	return int(n), true
}

func readLine(r io.Reader) (string, error) {
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// readLineContext is readLine that gives up when ctx ends: a read of a terminal cannot be interrupted, so it goes on in a goroutine whose line nobody takes,
// and the process, which a cancelled command ends, takes the goroutine with it.
func readLineContext(ctx context.Context, r io.Reader) (string, error) {
	type answer struct {
		line string
		err  error
	}
	answered := make(chan answer, 1)
	go func() {
		line, err := readLine(r)
		answered <- answer{line, err}
	}()
	select {
	case got := <-answered:
		return got.line, got.err
	case <-ctx.Done():
		return "", context.Cause(ctx)
	}
}

