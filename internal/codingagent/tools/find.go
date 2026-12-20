package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/jsstring"
	"github.com/Pi-in-Go/PiG/internal/nodepath"
	"github.com/Pi-in-Go/PiG/internal/nodespawn"
)

// ─── Find Tool ────────────────────────────────────────────────────────────────

type findParams struct {
	Path    string   `json:"path,omitempty"`
	Pattern string   `json:"pattern"`
	Limit   *float64 `json:"limit,omitempty"`
}

// findDefaultLimit mirrors upstream find.ts DEFAULT_LIMIT.
const findDefaultLimit = 1000

// FindGlobOptions is the glob operation's ignore list and requested result limit.
type FindGlobOptions struct {
	Ignore []string
	Limit  float64
}

// FindOperations delegates existence and glob lookup. Execute waits for each callback and discards its result after cancellation.
// Ports packages/coding-agent/src/core/tools/find.ts.
type FindOperations struct {
	Exists func(string) (bool, error)
	Glob   func(string, string, FindGlobOptions) ([]string, error)
}

// FindTool searches for files with fd, mirroring upstream find.ts.
//
// FdPath, when non-empty, pins the fd binary. Otherwise fd is resolved on
// every call through Tools (upstream ensureTool: <agentDir>/bin, PATH, then
// a download); with no Tools, PATH only.
type FindTool struct {
	CWD        string
	FdPath     string
	Tools      *ToolsManager
	Operations *FindOperations

	// gitRepoLookup replaces the .git lookup above the search path in tests.
	gitRepoLookup func(searchPath string) bool
}

func (t *FindTool) Name() string  { return "find" }
func (t *FindTool) Label() string { return "" }

func (t *FindTool) Schema() ai.ToolSchema { return t.schema(false) }

// BorrowedSchema is Schema with the parameters shared, not copied: the caller reads them and never modifies them.
func (t *FindTool) BorrowedSchema() ai.ToolSchema { return t.schema(true) }

func (t *FindTool) schema(borrow bool) ai.ToolSchema {
	return toolSchemaWithParameters(ai.ToolSchema{
		Name:        "find",
		Description: "Search for files by glob pattern. Returns matching file paths relative to the search directory. Respects .gitignore. Output is truncated to 1000 results or 50KB (whichever is hit first).",
	}, `{"type":"object","required":["pattern"],"properties":{
		"pattern":{"type":"string","description":"Glob pattern relative to the search directory, e.g. 'src/**/*.ts'. Without '/', e.g. '*.ts', it matches file names at any depth"},
		"path":{"type":"string","description":"Directory to search in (default: current directory)"},
		"limit":{"type":"number","description":"Maximum number of results (default: 1000)"}
	}}`, borrow)
}

func (t *FindTool) ExecutionMode() agent.ToolExecutionMode { return agent.ToolModeParallel }

// Execute mirrors upstream find.ts execute over fd.
func (t *FindTool) Execute(ctx context.Context, _ string, rawParams json.RawMessage, _ agent.ToolUpdateCallback) (agent.AgentToolResult, error) {
	var p findParams
	if err := json.Unmarshal(rawParams, &p); err != nil {
		return agent.AgentToolResult{}, fmt.Errorf("find: invalid params: %w", err)
	}
	if ctx.Err() != nil {
		return findError("Operation aborted"), nil
	}
	searchDir := p.Path
	if searchDir == "" {
		searchDir = "."
	}
	cwd, err := toolCWD(ctx, t.CWD)
	if err != nil {
		return agent.AgentToolResult{}, err
	}
	searchPath, err := resolvePath(cwd, searchDir)
	if err != nil {
		return agent.AgentToolResult{}, err
	}
	effectiveLimit := float64(findDefaultLimit)
	if p.Limit != nil {
		effectiveLimit = *p.Limit
	}
	// Pi main 676af1d77 (#11747) reads a limit below 1 as 1 (fd treats --max-results 0 as unlimited)
	// and floors a fractional one.
	effectiveLimit = math.Max(1, math.Floor(effectiveLimit))

	if t.Operations != nil && t.Operations.Glob != nil {
		return t.findWithOperations(ctx, p.Pattern, searchPath, effectiveLimit), nil
	}

	fdPath := ensureSearchTool(ctx, t.FdPath, t.Tools, "fd")
	if ctx.Err() != nil {
		return findError("Operation aborted"), nil
	}
	if fdPath == "" {
		return findError("fd is not available and could not be downloaded"), nil
	}

	// Pi 1.5.1 (#9262, #11972): see newFindFdInvocation for the arguments.
	invocation, err := newFindFdInvocation(p.Pattern, searchPath, effectiveLimit, t.insideGitRepo(searchPath))
	if err != nil {
		return findError(err.Error()), nil
	}
	// An abort during the .git lookup above already returned the aborted result, but there was no child to stop yet. Do not start fd (Pi 1.5.1 #11974).
	if ctx.Err() != nil {
		return findError("Operation aborted"), nil
	}

	fdCtx, stopFd := context.WithCancel(ctx)
	defer stopFd()

	cmd := exec.CommandContext(fdCtx, fdPath, invocation.args...)
	nodespawn.SetProgram(cmd)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		// Upstream's catch rejects with an error spawn throws unchanged; only
		// the child's error event adds the prefix.
		if spawnErr, ok := errors.AsType[*nodespawn.Error](err); ok && spawnErr.Thrown {
			return findError(err.Error()), nil
		}
		return findError("Failed to run fd: " + err.Error()), nil
	}
	waitErr := cmd.Wait()
	if ctx.Err() != nil {
		return findError("Operation aborted"), nil
	}
	// readline decodes the child's bytes as UTF-8 (one U+FFFD per ill-formed subpart) before it splits them.
	lines := readlineLines(jsstring.FromUTF8([]byte(stdout.String())))
	var relativized []string
	for _, raw := range lines {
		line := jsstring.Trim(strings.TrimSuffix(raw, "\r"))
		if line == "" {
			continue
		}
		relativized = append(relativized, relativizeFindResultPath(line, searchPath))
	}
	if waitErr != nil && len(relativized) == 0 {
		msg := jsstring.Trim(stderr.String())
		if msg == "" {
			code := -1
			if exitErr, ok := errors.AsType[*exec.ExitError](waitErr); ok {
				code = exitErr.ExitCode()
			}
			msg = fmt.Sprintf("fd exited with code %d", code)
		}
		return findError(msg), nil
	}
	if len(relativized) == 0 {
		return agent.AgentToolResult{Content: []ai.ToolResultMessageContent{ai.TextContent{Text: "No files found matching pattern"}}}, nil
	}
	resultLimitReached := float64(len(relativized)) > effectiveLimit
	if resultLimitReached {
		//portlint:allow numbers len(relativized) > effectiveLimit and effectiveLimit is floored above, so int holds it exactly and slice(0, effectiveLimit) takes the first effectiveLimit results
		relativized = relativized[:int(effectiveLimit)]
	}
	return formatFindResults(relativized, effectiveLimit, resultLimitReached, false), nil
}

func (t *FindTool) findWithOperations(ctx context.Context, pattern, searchPath string, limit float64) agent.AgentToolResult {
	ops := t.Operations
	if ops.Exists == nil {
		return findError("ops.exists is not a function")
	}
	exists, err := ops.Exists(searchPath)
	if ctx.Err() != nil {
		return findError("Operation aborted")
	}
	if err != nil {
		return findError(err.Error())
	}
	if !exists {
		return findError("Path not found: " + searchPath)
	}
	results, err := ops.Glob(pattern, searchPath, FindGlobOptions{Ignore: []string{"**/node_modules/**", "**/.git/**"}, Limit: limit + 1})
	if ctx.Err() != nil {
		return findError("Operation aborted")
	}
	if err != nil {
		return findError(err.Error())
	}
	if len(results) == 0 {
		return agent.AgentToolResult{Content: []ai.ToolResultMessageContent{ai.TextContent{Text: "No files found matching pattern"}}}
	}
	limitReached := false
	// A custom glob receives limit+1; the extra result only reports that the limit was reached.
	if float64(len(results)) > limit {
		//portlint:allow numbers len(results) > limit and limit is the whole number the caller floored, so int holds it exactly and slice(0, limit) takes the first limit results
		results = results[:int(limit)]
		limitReached = true
	}
	relativized := make([]string, len(results))
	for i, result := range results {
		relativized[i] = relativizeFindResultPath(result, searchPath)
	}
	return formatFindResults(relativized, limit, limitReached, true)
}

func formatFindResults(relativized []string, effectiveLimit float64, resultLimitReached, custom bool) agent.AgentToolResult {
	// Number.MAX_SAFE_INTEGER is observable in the truncation details, even though only bytes cap this tool.
	tr := TruncateHead(strings.Join(relativized, "\n"), truncationLimits(DefaultMaxBytes, 1<<53-1))
	resultOutput := tr.Content
	details := &FindDetails{}
	var notices []string
	if resultLimitReached {
		notice := jsNumber(effectiveLimit) + " results limit reached"
		if !custom {
			notice += ". Use limit=" + jsNumber(effectiveLimit*2) + " for more, or refine pattern"
		}
		notices = append(notices, notice)
		details.ResultLimitReached = new(effectiveLimit)
	}
	if tr.Truncated {
		notices = append(notices, FormatSize(DefaultMaxBytes)+" limit reached")
		trc := tr
		details.Truncation = &trc
	}
	result := agent.AgentToolResult{}
	if len(notices) > 0 {
		resultOutput += "\n\n[" + strings.Join(notices, ". ") + "]"
		result.Details = details
	}
	resultOutput = sharedOutput(details.Truncation, resultOutput)
	result.Content = []ai.ToolResultMessageContent{ai.TextContent{Text: resultOutput}}
	return result
}

func findError(message string) agent.AgentToolResult {
	return agent.AgentToolResult{Content: []ai.ToolResultMessageContent{ai.TextContent{Text: message}}, Details: map[string]any{}, IsError: true, Thrown: true}
}

// insideGitRepo reports whether searchPath or an ancestor has a .git entry.
func insideGitRepo(searchPath string) bool {
	for current := searchPath; ; {
		if fileExists(filepath.Join(current, ".git")) {
			return true
		}
		parent := filepath.Dir(current)
		if parent == current {
			return false
		}
		current = parent
	}
}

// readlineLines splits output the way Node readline emits "line" events:
// on "\n" (and "\r\n"), with no event for the empty text after a final
// newline.
func readlineLines(output string) []string {
	if output == "" {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(output, "\n"), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSuffix(line, "\r")
	}
	return lines
}

// relativizeFindResultPath mirrors upstream relativizeFindResultPath on the POSIX path module: an absolute result
// becomes relative to the search root, and a trailing separator (a directory) is kept.
func relativizeFindResultPath(resultPath, searchPath string) string {
	return relativizeFindResultPathFor(resultPath, searchPath, nodepath.Process())
}

// relativizeFindResultPathFor is relativizeFindResultPath with the process state env passed in.
// A working directory that cannot be read leaves the result unrelativized.
func relativizeFindResultPathFor(resultPath, searchPath string, env nodepath.Env) string {
	hadTrailingSeparator := strings.HasSuffix(resultPath, "/")
	relativePath := resultPath
	if nodepath.PosixIsAbsolute(resultPath) {
		if rel, err := nodepath.PosixRelative(env, searchPath, resultPath); err == nil {
			relativePath = rel
		}
	}
	if hadTrailingSeparator && !strings.HasSuffix(relativePath, "/") {
		return relativePath + "/"
	}
	return relativePath
}

// insideGitRepo is the .git lookup above the search path; gitRepoLookup replaces it in tests.
func (t *FindTool) insideGitRepo(searchPath string) bool {
	if t.gitRepoLookup != nil {
		return t.gitRepoLookup(searchPath)
	}
	return insideGitRepo(searchPath)
}

// findFdInvocation is the fd command line of one find call.
type findFdInvocation struct {
	args []string
}

// findGlobEscaper is find.ts's searchPath.replace(/[\\*?[\]{}]/g, "\\$&"): the search path as literal text of an fd glob.
var findGlobEscaper = strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`, `]`, `\]`, `{`, `\{`, `}`, `\}`)

// newFindFdInvocation builds find.ts's fd arguments. A `\` in the pattern stays
// a glob escape. Its options keep fd's glob behaviour: `*` matches dotfiles, `+(a|b)` is literal,
// and an all-lowercase pattern matches case-insensitively (smart case).
// Pi 282b01c80 (#12116, #12066): a relative path pattern is anchored at the search path, like grep's glob: "src/*.ts" finds "src/a.ts" but not
// "pkg/src/b.ts", and "**/src/*.ts" finds both. The former leading "**/" matched through the folders above the search path.
func newFindFdInvocation(pattern, searchPath string, effectiveLimit float64, insideGit bool) (findFdInvocation, error) {
	args := []string{"--color=never", "--hidden"}
	// fd ignores .gitignore outside git repos unless --no-require-git; inside a repo its git-aware default stops parent rules at nested repos
	// (upstream #5960).
	if !insideGit {
		args = append(args, "--no-require-git")
	}
	// fd --glob matches the basename unless --full-path is set; in --full-path mode it matches the absolute candidate path.
	effectivePattern := pattern
	// fd's full paths never contain "/./", so "./src/*.ts" would find nothing; drop the leading "./" (upstream #12020).
	for strings.HasPrefix(effectivePattern, "./") {
		//portlint:allow utf16units the two bytes are the ASCII "./" the loop condition matched, so a byte and a UTF-16 offset agree
		effectivePattern = effectivePattern[2:]
	}
	isPathPattern := strings.Contains(effectivePattern, "/")
	// fd's smart case: an all-lowercase pattern matches case-insensitively.
	ignoreCase := effectivePattern == jsstring.ToLower(effectivePattern)
	isRelativePathPattern := isPathPattern && !nodepath.PosixIsAbsolute(effectivePattern)
	// One result past the limit tells "exactly N matches" from "more than N".
	args = append(args, "--glob", "--max-results", jsNumber(effectiveLimit+1))
	if isPathPattern {
		args = append(args, "--full-path")
	}
	if isRelativePathPattern {
		// fd matches the absolute path, so the pattern is prefixed with the glob-escaped search path. Smart case is decided by the user's
		// pattern, not by the search path's letters, so it is set explicitly.
		effectivePattern = findGlobEscaper.Replace(strings.TrimRight(searchPath, "/")) + "/" + effectivePattern
		if ignoreCase {
			args = append(args, "--ignore-case")
		}
	}
	return findFdInvocation{args: append(args, "--", effectivePattern, searchPath)}, nil
}
