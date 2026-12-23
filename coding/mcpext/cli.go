package mcpext

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode/utf16"

	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/internal/jsonstringify"
	"github.com/Pi-in-Go/PiG/internal/orderedjson"
)

// Ports packages/coding-agent/src/extensions/mcp/cli.ts.
//
// `pi mcp`: add, remove, and check MCP servers outside a session. Agents run
// it through bash to configure servers and verify an `mcp.json` they wrote.

// McpCommandOptions configure [RunMcpCommand].
type McpCommandOptions struct {
	Cwd      string
	AgentDir string
	// AppName and ConfigDirName are the CLI name and the per-project configuration directory, `pi` and `.pi` upstream. Defaults: "pig" and ".pig".
	AppName       string
	ConfigDirName string
	// ProviderToken returns the token of a pi provider, refreshed when expired, for servers with `auth.provider`; "" when the provider has none. Nil sends no token.
	ProviderToken func(ctx context.Context, provider string) string
	// IsProjectTrusted reports whether the project at cwd is trusted; an error ends the command with exit code 1. Nil means untrusted.
	IsProjectTrusted func(cwd string) (bool, error)
	// Color styles the help text and hints as a terminal renders chalk.bold and chalk.dim.
	Color bool
	// Log and Error receive the output lines. Defaults: standard output and standard error.
	Log   func(line string)
	Error func(line string)
}

type mcpCLI struct {
	options McpCommandOptions
	app     string
	dir     string
	log     func(string)
	error   func(string)
}

func (c *mcpCLI) bold(text string) string {
	if c.options.Color {
		return "\x1b[1m" + text + "\x1b[22m"
	}
	return text
}

func (c *mcpCLI) dim(text string) string {
	if c.options.Color {
		return "\x1b[2m" + text + "\x1b[22m"
	}
	return text
}

func (c *mcpCLI) helpHint() string {
	return c.dim(fmt.Sprintf(`Use "%s mcp --help" for usage.`, c.app))
}

func (c *mcpCLI) help() string {
	text := `%[1]s
  %[2]s mcp add <server> [options] -- <command> [args...]
  %[2]s mcp add <server> [options] --url <url>
  %[2]s mcp remove <server> [-l]
  %[2]s mcp list [--json]
Configure and check MCP servers without starting a session.
Reads ~/%[3]s/agent/mcp.json and, in trusted projects, %[3]s/mcp.json.

Commands:
  add <server>            Add or replace a server in mcp.json
  remove <server>         Remove a server from mcp.json
  list                    Show state, tools, and errors (exits 1 on failure)
Options for add and remove:
  -l, --local             Use %[3]s/mcp.json in the current project instead of the global file

Options for add:
  --url <url>             Streamable HTTP server URL (instead of a command)
  --env <KEY=VALUE>       Environment variable for a stdio server (repeatable)
  --cwd <dir>             Working directory for a stdio server
  --header <KEY=VALUE>    HTTP header (repeatable)
  --bearer-token-env-var <NAME>
                          Send "Authorization: Bearer ${NAME}"
  --exposure <mode>       deferred (default), direct, or hidden
  --description <text>    What the server offers, shown in the system prompt

Other options:
  --json                  Print the list as JSON`
	return fmt.Sprintf(text, c.bold("Usage:"), c.app, c.dir)
}

// serverReport is the state of one server as `list` prints it.
type serverReport struct {
	name   string
	scope  string
	source string
	// override is the project `mcp.json` that overrides `enabled`, `exposure`, or `toolExposure` of this global server.
	override  string
	enabled   bool
	exposure  string
	transport string
	// authProvider is the pi provider whose token the server receives, from `auth.provider`.
	authProvider string
	state        string
	tools        []string
	// toolExposure lists the tools whose exposure differs from the server's, in tool order.
	toolExposure [][2]string
	// resources is whether the server offers resources; they are not listed.
	resources bool
	err       string
}

func (r serverReport) toolExposureOf(tool string) (string, bool) {
	for _, pair := range r.toolExposure {
		if pair[0] == tool {
			return pair[1], true
		}
	}
	return "", false
}

// authProviderOf is the pi provider named by an HTTP server's `auth.provider`, or "".
func authProviderOf(entry McpServerEntry) string {
	if entry.Config.IsHTTP() && entry.Config.Auth != nil {
		return entry.Config.Auth.Provider
	}
	return ""
}

func (c *mcpCLI) newConnection(entry McpServerEntry) (*Connection, error) {
	return NewConnection(ConnectionOptions{
		Entry:           entry,
		Cwd:             c.options.Cwd,
		CreateTransport: CreateDefaultTransport,
		ProviderToken:   c.options.ProviderToken,
		Log:             NewMcpServerLog(filepath.Join(c.options.AgentDir, "mcp.log")),
		OnTools:         func(*Connection) {},
	})
}

type optionKind int

const (
	optionFlag optionKind = iota + 1
	optionValue
	optionList
)

// optionAliases are the short spellings of options. `-l`/`--local` match `pi install`.
var optionAliases = map[string]string{"-l": "--local"}

type parsedOptions struct {
	positional []string
	values     map[string]string
	flags      map[string]bool
	// lists holds the values of `list` options, in order.
	lists map[string][]string
}

func (p parsedOptions) has(name string) bool {
	_, isValue := p.values[name]
	return isValue || p.flags[name]
}

// parseOptions parses `--name value` options; it returns false after reporting an unknown one. `--` ends the options, as does reaching maxPositionals positional arguments: the remaining arguments are positional, so a command's own options (`add <server> <command> --flag`) are passed through.
func (c *mcpCLI) parseOptions(args []string, known map[string]optionKind, maxPositionals int) (parsedOptions, bool) {
	parsed := parsedOptions{values: map[string]string{}, flags: map[string]bool{}, lists: map[string][]string{}}
	for index := 0; index < len(args); index++ {
		typed := args[index]
		arg := typed
		if alias, ok := optionAliases[arg]; ok {
			arg = alias
		}
		if arg == "--" || len(parsed.positional) >= maxPositionals {
			rest := args[index:]
			if arg == "--" {
				rest = args[index+1:]
			}
			parsed.positional = append(parsed.positional, rest...)
			break
		}
		if !strings.HasPrefix(arg, "--") {
			parsed.positional = append(parsed.positional, arg)
			continue
		}
		name := arg[2:]
		// pig divergence (D645): the known options are own entries, so `--constructor`, `--toString` or `--__proto__` is an unknown option; Pi's `known[name]` on a plain object finds the inherited member and takes the option, with the argument after it, as known.
		kind, ok := known[name]
		if !ok {
			c.error(fmt.Sprintf("Unknown option %s.\n%s", typed, c.helpHint()))
			return parsedOptions{}, false
		}
		if kind == optionFlag {
			parsed.flags[name] = true
			continue
		}
		index++
		if index >= len(args) {
			c.error(arg + " needs a value.")
			return parsedOptions{}, false
		}
		if kind == optionList {
			parsed.lists[name] = append(parsed.lists[name], args[index])
		} else {
			parsed.values[name] = args[index]
		}
	}
	return parsed, true
}

// RunMcpCommand runs `mcp <args>` and returns the exit code.
func RunMcpCommand(ctx context.Context, args []string, options McpCommandOptions) int {
	c := &mcpCLI{options: options, app: options.AppName, dir: options.ConfigDirName, log: options.Log, error: options.Error}
	if c.app == "" {
		c.app = "pig"
	}
	if c.dir == "" {
		c.dir = ".pig"
	}
	if c.log == nil {
		c.log = func(line string) { _, _ = fmt.Fprintln(os.Stdout, line) }
	}
	if c.error == nil {
		c.error = func(line string) { _, _ = fmt.Fprintln(os.Stderr, line) }
	}
	if len(args) == 0 || args[0] == "help" || slices.Contains(args, "--help") || slices.Contains(args, "-h") {
		c.log(c.help())
		return 0
	}
	command, rest := args[0], args[1:]
	projectConfig := filepath.Join(options.Cwd, c.dir, "mcp.json")
	switch command {
	case "add":
		return c.add(rest, projectConfig)
	case "remove":
		return c.remove(rest, projectConfig)
	}
	projectTrusted, err := c.trusted()
	if err != nil {
		c.error(err.Error())
		return 1
	}
	loaded := LoadMcpConfig(LoadOptions{AgentDir: options.AgentDir, Cwd: options.Cwd, ProjectTrusted: projectTrusted, ConfigDirName: c.dir})
	untrustedNote := ""
	if !projectTrusted && fileExists(projectConfig) {
		untrustedNote = fmt.Sprintf("%s is ignored because the project is not trusted. Start %s in the project to trust it.", projectConfig, c.app)
	}
	switch command {
	case "list":
		parsed, ok := c.parseOptions(rest, map[string]optionKind{"json": optionFlag}, math.MaxInt)
		if !ok {
			return 1
		}
		if len(parsed.positional) > 0 {
			c.error(fmt.Sprintf("Usage: %s mcp list [--json]\n%s", c.app, c.helpHint()))
			return 1
		}
		return c.list(ctx, loaded, parsed.flags["json"], untrustedNote)
	}
	c.error(fmt.Sprintf("Unknown mcp command \"%s\".\n%s", command, c.helpHint()))
	return 1
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func (c *mcpCLI) trusted() (bool, error) {
	if c.options.IsProjectTrusted == nil {
		return false, nil
	}
	return c.options.IsProjectTrusted(c.options.Cwd)
}

func editDistance(a, b string) int {
	ua, ub := utf16.Encode([]rune(a)), utf16.Encode([]rune(b))
	previous := make([]int, len(ub)+1)
	for j := range previous {
		previous[j] = j
	}
	for i := 1; i <= len(ua); i++ {
		current := make([]int, len(ub)+1)
		current[0] = i
		for j := 1; j <= len(ub); j++ {
			cost := 1
			if ua[i-1] == ub[j-1] {
				cost = 0
			}
			current[j] = min(previous[j]+1, current[j-1]+1, previous[j-1]+cost)
		}
		previous = current
	}
	return previous[len(ub)]
}

// parsePairs parses the `KEY=VALUE` pairs of a repeatable option into an object in insertion order. It returns false after reporting a malformed pair.
func (c *mcpCLI) parsePairs(option string, pairs []string) (*orderedjson.Object, bool) {
	record := orderedjson.New()
	for _, pair := range pairs {
		separator := strings.Index(pair, "=")
		if separator <= 0 {
			c.error(fmt.Sprintf(`--%s expects KEY=VALUE, got "%s".`, option, pair))
			return nil, false
		}
		_ = record.SetValue(pair[:separator], pair[separator+1:])
	}
	return record, true
}

func (c *mcpCLI) add(args []string, projectConfig string) int {
	usage := fmt.Sprintf("Usage: %s mcp add <server> [options] (--url <url> | -- <command> [args...])\n%s", c.app, c.helpHint())
	parsed, ok := c.parseOptions(args, map[string]optionKind{
		"local":                optionFlag,
		"url":                  optionValue,
		"env":                  optionList,
		"cwd":                  optionValue,
		"header":               optionList,
		"bearer-token-env-var": optionValue,
		"exposure":             optionValue,
		"description":          optionValue,
	}, 2)
	if !ok {
		return 1
	}
	var name string
	var command []string
	if len(parsed.positional) > 0 {
		name, command = parsed.positional[0], parsed.positional[1:]
	}
	serverURL, hasURL := parsed.values["url"]
	if name == "" || !hasURL == (len(command) == 0) {
		c.error(usage)
		return 1
	}
	httpOnly := []string{"header", "bearer-token-env-var"}
	stdioOnly := []string{"env", "cwd"}
	misplacedOptions := httpOnly
	if hasURL {
		misplacedOptions = stdioOnly
	}
	for _, option := range misplacedOptions {
		if _, isList := parsed.lists[option]; parsed.has(option) || isList {
			applies := "stdio servers"
			if !hasURL {
				applies = "HTTP servers (--url)"
			}
			c.error(fmt.Sprintf("--%s only applies to %s.", option, applies))
			return 1
		}
	}

	config := orderedjson.New()
	if hasURL {
		headers, ok := c.parsePairs("header", parsed.lists["header"])
		if !ok {
			return 1
		}
		if bearer, ok := parsed.values["bearer-token-env-var"]; ok {
			_ = headers.SetValue("Authorization", "Bearer ${"+bearer+"}")
		}
		_ = config.SetValue("url", serverURL)
		if headers.Len() > 0 {
			config.Set("headers", mustMarshal(headers))
		}
	} else {
		env, ok := c.parsePairs("env", parsed.lists["env"])
		if !ok {
			return 1
		}
		_ = config.SetValue("command", command[0])
		if len(command) > 1 {
			_ = config.SetValue("args", command[1:])
		}
		if env.Len() > 0 {
			config.Set("env", mustMarshal(env))
		}
		if cwd, ok := parsed.values["cwd"]; ok {
			_ = config.SetValue("cwd", cwd)
		}
	}
	if exposure, ok := parsed.values["exposure"]; ok {
		_ = config.SetValue("exposure", exposure)
	}
	if description, ok := parsed.values["description"]; ok {
		_ = config.SetValue("description", description)
	}
	raw := mustMarshal(config)
	validated, message := extension.ValidateMcpServerConfig(name, raw)
	if message != "" {
		c.error(message)
		return 1
	}
	// The saved entry is the validated copy, whose exposure aliases are resolved in place (cli.ts addMcpServerConfig(path, name, validated)).
	if _, ok := parsed.values["exposure"]; ok {
		_ = config.SetValue("exposure", string(validated.Exposure))
		raw = mustMarshal(config)
	}

	project := parsed.flags["local"]
	path := filepath.Join(c.options.AgentDir, "mcp.json")
	scope := "global"
	if project {
		path, scope = projectConfig, "project"
	}
	replaced, err := AddMcpServerConfigJSON(path, name, raw)
	if err != nil {
		c.error(fmt.Sprintf("Could not update %s: %s", path, err))
		return 1
	}
	verb := "Added"
	if replaced {
		verb = "Replaced"
	}
	c.log(fmt.Sprintf(`%s %s MCP server "%s" in %s.`, verb, scope, name, path))
	if project {
		trusted, err := c.trusted()
		if err != nil {
			c.error(err.Error())
			return 1
		}
		if !trusted {
			c.log(fmt.Sprintf("The project is not trusted, so %s is ignored until you start %s in the project and trust it.", path, c.app))
		}
	}
	c.log(fmt.Sprintf("Check it with: %s mcp list", c.app))
	return 0
}

// mustMarshal is the JSON text of an object whose members are all valid JSON, as every object this file builds is.
func mustMarshal(object *orderedjson.Object) json.RawMessage {
	raw, _ := object.MarshalJSON()
	return raw
}

func (c *mcpCLI) remove(args []string, projectConfig string) int {
	parsed, ok := c.parseOptions(args, map[string]optionKind{"local": optionFlag}, math.MaxInt)
	if !ok {
		return 1
	}
	if len(parsed.positional) == 0 || parsed.positional[0] == "" || len(parsed.positional) > 1 {
		c.error(fmt.Sprintf("Usage: %s mcp remove <server> [-l]\n%s", c.app, c.helpHint()))
		return 1
	}
	name := parsed.positional[0]
	project := parsed.flags["local"]
	path := filepath.Join(c.options.AgentDir, "mcp.json")
	scope := "global"
	if project {
		path, scope = projectConfig, "project"
	}
	removed, err := RemoveMcpServerConfig(path, name)
	if err != nil {
		c.error(fmt.Sprintf("Could not update %s: %s", path, err))
		return 1
	}
	if removed {
		c.log(fmt.Sprintf(`Removed %s MCP server "%s" from %s.`, scope, name, path))
		return 0
	}
	other := ""
	for _, server := range LoadMcpConfig(LoadOptions{AgentDir: c.options.AgentDir, Cwd: c.options.Cwd, ProjectTrusted: true, ConfigDirName: c.dir}).Servers {
		if server.Name == name && server.Scope != scope {
			hint := "omit --local"
			if server.Scope == "project" {
				hint = "use --local"
			}
			other = fmt.Sprintf(" It is defined in %s; %s.", server.Source, hint)
			break
		}
	}
	c.error(fmt.Sprintf(`No %s MCP server named "%s" in %s.%s`, scope, name, path, other))
	return 1
}

// report connects to one enabled server and records what `list` prints.
func (c *mcpCLI) report(ctx context.Context, entry McpServerEntry) serverReport {
	config := entry.Config
	scope := entry.Scope
	if scope == "" {
		scope = "global"
	}
	report := serverReport{
		name: entry.Name, scope: scope, source: entry.Source, override: entry.Override,
		enabled:      config.Enabled == nil || *config.Enabled,
		exposure:     string(exposureOf(entry)),
		transport:    describeTransport(entry),
		authProvider: authProviderOf(entry),
		state:        "disabled",
		tools:        []string{},
	}
	if !report.enabled {
		return report
	}
	connection, err := c.newConnection(entry)
	if err != nil {
		report.state, report.err = string(StateFailed), err.Error()
		return report
	}
	// The connection records the state and error.
	_, _ = connection.GetClient(ctx)
	report.state = string(connection.State())
	for _, tool := range connection.Tools() {
		report.tools = append(report.tools, tool.Name)
		if exposure := string(extension.GetMcpToolExposure(config, tool.Name)); exposure != report.exposure {
			report.toolExposure = append(report.toolExposure, [2]string{tool.Name, exposure})
		}
	}
	report.resources = connection.HasResources()
	if report.state != string(StateConnected) {
		report.err = connection.Error()
	}
	connection.Close()
	return report
}

func (r serverReport) jsonObject() *orderedjson.Object {
	object := orderedjson.New()
	_ = object.SetValue("name", r.name)
	_ = object.SetValue("scope", r.scope)
	_ = object.SetValue("source", r.source)
	if r.override != "" {
		_ = object.SetValue("override", r.override)
	}
	_ = object.SetValue("enabled", r.enabled)
	_ = object.SetValue("exposure", r.exposure)
	_ = object.SetValue("transport", r.transport)
	if r.authProvider != "" {
		_ = object.SetValue("authProvider", r.authProvider)
	}
	_ = object.SetValue("state", r.state)
	_ = object.SetValue("tools", r.tools)
	if len(r.toolExposure) > 0 {
		overrides := orderedjson.New()
		for _, pair := range r.toolExposure {
			_ = overrides.SetValue(pair[0], pair[1])
		}
		object.Set("toolExposure", mustMarshal(overrides))
	}
	if r.resources {
		_ = object.SetValue("resources", true)
	}
	if r.err != "" {
		_ = object.SetValue("error", r.err)
	}
	return object
}

func (c *mcpCLI) list(ctx context.Context, loaded LoadedMcpConfig, asJSON bool, untrustedNote string) int {
	reports := make([]serverReport, len(loaded.Servers))
	var wg sync.WaitGroup
	for i, entry := range loaded.Servers {
		wg.Go(func() { reports[i] = c.report(ctx, entry) })
	}
	wg.Wait()
	failed := len(loaded.Errors) > 0
	for _, report := range reports {
		if report.enabled && report.state != string(StateConnected) {
			failed = true
		}
	}

	if asJSON {
		servers := make([]json.RawMessage, len(reports))
		for i, report := range reports {
			servers[i] = mustMarshal(report.jsonObject())
		}
		document := orderedjson.New()
		_ = document.SetValue("servers", servers)
		errorsList := loaded.Errors
		if errorsList == nil {
			errorsList = []string{}
		}
		_ = document.SetValue("errors", errorsList)
		if untrustedNote != "" {
			_ = document.SetValue("note", untrustedNote)
		}
		// JSON.stringify(value, null, 2)
		canonical, err := jsonstringify.Canonicalize(mustMarshal(document))
		var indented bytes.Buffer
		if err == nil {
			err = json.Indent(&indented, canonical, "", "  ")
		}
		if err != nil {
			c.error(err.Error())
			return 1
		}
		c.log(indented.String())
		return exitCode(failed)
	}
	if len(reports) == 0 && len(loaded.Errors) == 0 {
		c.log(fmt.Sprintf("No MCP servers configured. Add them to %s or %s/mcp.json.", filepath.Join(c.options.AgentDir, "mcp.json"), c.dir))
	}
	for _, report := range reports {
		var state string
		switch report.state {
		case string(StateConnected):
			plural := "s"
			if len(report.tools) == 1 {
				plural = ""
			}
			state = fmt.Sprintf("connected, %d tool%s", len(report.tools), plural)
		case string(StateNeedsAuth):
			state = "needs sign-in"
		default:
			state = report.state
		}
		c.log(fmt.Sprintf("%s: %s (%s, %s)", report.name, state, report.exposure, report.scope))
		c.log("  " + report.transport)
		if report.override != "" {
			c.log("  project override: " + report.override)
		}
		if report.state == string(StateNeedsAuth) && report.authProvider != "" {
			c.log("  sign in with: /login " + report.authProvider + " in " + c.app)
		}
		if len(report.tools) > 0 {
			tools := make([]string, len(report.tools))
			for i, tool := range report.tools {
				tools[i] = tool
				if exposure, ok := report.toolExposureOf(tool); ok && exposure != "" {
					tools[i] = fmt.Sprintf("%s [%s]", tool, exposure)
				}
			}
			c.log("  tools: " + strings.Join(tools, ", "))
		}
		if report.resources {
			c.log("  offers resources")
		}
		if report.err != "" {
			//portlint:allow pathseparators splits an error message, not a file, as Pi's report.error.split("\n") does (extensions/mcp/cli.ts:509)
			c.log("  " + strings.Join(strings.Split(report.err, "\n"), "\n  "))
		}
	}
	for _, configError := range loaded.Errors {
		c.log("config error: " + configError)
	}
	if untrustedNote != "" {
		c.log(untrustedNote)
	}
	return exitCode(failed)
}

func exitCode(failed bool) int {
	if failed {
		return 1
	}
	return 0
}
