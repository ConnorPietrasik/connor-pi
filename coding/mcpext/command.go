package mcpext

// Ports the `/mcp` command of packages/coding-agent/src/extensions/mcp/index.ts (registerCommand "mcp", pickServer).

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Pi-in-Go/PiG/coding/extension"
)

// McpUsage is MCP_USAGE.
// upstream: packages/coding-agent/src/extensions/mcp/index.ts:160
const McpUsage = "Usage: /mcp, /mcp reconnect [server]"

// CommandContext is the part of ExtensionCommandContext the `/mcp` handler uses.
type CommandContext struct {
	EventContext
	// Mode is the mode the command runs in; the manager view opens only in the terminal UI.
	Mode extension.ExtensionMode
	// HasUI reports whether the mode can ask the user.
	HasUI bool
	// Select shows a selector (ctx.ui.select) and returns the choice; ok is false when the user cancelled.
	Select func(ctx context.Context, title string, options []string) (choice string, ok bool)
	// Input shows a text input (ctx.ui.input) that ends when ctx is done; ok is false when the user cancelled.
	Input func(ctx context.Context, title, placeholder string) (value string, ok bool)
	// ShowManager runs manage in the manager view (showMcpManager) and returns when it does.
	ShowManager func(ctx context.Context, manage func(ui McpUi) error) error
}

// CompleteCommand is the argument completion of `/mcp`; it returns nil where upstream returns null.
// upstream: packages/coding-agent/src/extensions/mcp/index.ts:904-924
func (e *Extension) CompleteCommand(prefix string) []extension.AutocompleteItem {
	trimmed := strings.TrimLeftFunc(prefix, isJSWhitespace)
	words := strings.FieldsFunc(trimmed, isJSWhitespace)
	// JavaScript's split(/\s+/) keeps the empty word after trailing whitespace, and yields one empty word for "".
	if last, _ := utf8.DecodeLastRuneInString(trimmed); trimmed == "" || isJSWhitespace(last) {
		words = append(words, "")
	}
	if len(words) > 2 {
		return nil
	}
	if len(words) == 1 {
		var items []extension.AutocompleteItem
		if strings.HasPrefix("reconnect", words[0]) {
			items = append(items, extension.AutocompleteItem{Value: "reconnect ", Label: "reconnect"})
		}
		return items
	}
	if words[0] != "reconnect" {
		return nil
	}
	name := words[1]
	e.mu.Lock()
	servers := slices.Clone(e.servers)
	e.mu.Unlock()
	var items []extension.AutocompleteItem
	for _, s := range servers {
		if !e.hasConnection(s) || !strings.HasPrefix(s.entry.Name, name) {
			continue
		}
		items = append(items, extension.AutocompleteItem{
			Value: "reconnect " + s.entry.Name, Label: s.entry.Name, Description: describeState(s, true),
		})
	}
	return items
}

func (e *Extension) hasConnection(s *server) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return s.connection.Load() != nil
}

func (e *Extension) connectionState(s *server) ServerState {
	e.mu.Lock()
	connection := s.connection.Load()
	e.mu.Unlock()
	if connection == nil {
		return ""
	}
	return connection.State()
}

// pick describes which servers a subcommand accepts.
type pick struct {
	eligible  func(*server) bool
	preferred func(*server) bool
	none      string
}

// pickServer resolves the server for a subcommand, asking when the name is omitted and ambiguous.
// upstream: packages/coding-agent/src/extensions/mcp/index.ts:729-756
func (e *Extension) pickServer(ctx context.Context, name string, c CommandContext, options pick) *server {
	if name != "" {
		s := e.findServer(name)
		switch {
		case s == nil:
			c.notify(fmt.Sprintf(`No MCP server named "%s".`, name), "error")
		case !options.eligible(s):
			c.notify(options.none, "error")
		default:
			return s
		}
		return nil
	}
	e.mu.Lock()
	servers := slices.Clone(e.servers)
	e.mu.Unlock()
	candidates := slices.DeleteFunc(servers, func(s *server) bool { return !options.eligible(s) })
	if len(candidates) == 0 {
		c.notify(options.none, "info")
		return nil
	}
	if len(candidates) == 1 {
		return candidates[0]
	}
	if preferred := slices.DeleteFunc(slices.Clone(candidates), func(s *server) bool { return !options.preferred(s) }); len(preferred) == 1 {
		return preferred[0]
	}
	names := make([]string, len(candidates))
	for i, s := range candidates {
		names[i] = s.entry.Name
	}
	choice, ok := "", false
	if c.Select != nil {
		choice, ok = c.Select(ctx, "MCP server", names)
	}
	if !ok {
		return nil
	}
	for _, s := range candidates {
		if s.entry.Name == choice {
			return s
		}
	}
	return nil
}

// RunCommand is the handler of `/mcp`.
// upstream: packages/coding-agent/src/extensions/mcp/index.ts:925-977
func (e *Extension) RunCommand(ctx context.Context, args string, c CommandContext) error {
	words := strings.FieldsFunc(args, isJSWhitespace)
	if len(words) == 0 {
		// The manager opens before the startup connections finish and shows them as they connect.
		if c.Mode == extension.ModeTUI && c.ShowManager != nil {
			return c.ShowManager(ctx, func(ui McpUi) error { return e.Manage(ctx, ui, c.EventContext) })
		}
		e.Pending()
		c.notify(e.FormatStatus(), "info")
		return nil
	}
	if len(words) > 2 {
		c.notify(McpUsage, "warning")
		return nil
	}
	e.Pending()
	action, name := words[0], ""
	if len(words) == 2 {
		name = words[1]
	}
	switch action {
	case "reconnect":
		s := e.pickServer(ctx, name, c, pick{
			eligible: e.hasConnection,
			preferred: func(s *server) bool {
				state := e.connectionState(s)
				return state == StateFailed || state == StateDisconnected
			},
			none: "No enabled MCP server to reconnect.",
		})
		if s == nil {
			return nil
		}
		if failure := e.Reconnect(ctx, s.entry.Name); failure != "" {
			c.notify(failure, "error")
			return nil
		}
		e.EnsureDiscoveryActive(c.EventContext)
		c.notify(fmt.Sprintf(`Reconnected to MCP server "%s" (%s).`, s.entry.Name, describeState(s, true)), "info")
	default:
		c.notify(McpUsage, "warning")
	}
	return nil
}
