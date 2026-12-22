package codingagent

// Ports packages/coding-agent/src/modes/interactive/interactive-mode.ts (footer wiring, logout).

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/nodespawn"
)

// catalogProviderName is the name of a catalog provider (providers/<id>.ts), or "" for a provider outside the catalog, whose name its registration or OAuth flow declares.
func catalogProviderName(id string) string {
	if slices.Contains(ai.GeneratedProviders, id) {
		return ai.ProviderDisplayName(id)
	}
	return ""
}

func (m *InteractiveMode) maskSecretInput() bool {
	if m.opts.SettingsManager != nil {
		return m.opts.SettingsManager.Get().GetMaskSecretInput()
	}
	return m.opts.Settings.GetMaskSecretInput()
}

// runOAuthLogout removes stored credentials for a provider.
// Mirrors upstream showOAuthSelector logout branch (interactive-mode.ts:4296-4308).
func (m *InteractiveMode) runOAuthLogout(ctx context.Context, provider string) error {
	auth, err := ai.NewAuthStorage(filepath.Join(m.opts.AgentDir, "auth.json"))
	if err != nil {
		return fmt.Errorf("auth storage: %w", err)
	}

	deleted := false
	if _, ok, _ := auth.Get(provider); ok {
		if err := auth.Delete(ctx, provider); err != nil {
			return fmt.Errorf("logout: %w", err)
		}
		deleted = true
	}
	// Upstream logout deletes through RuntimeCredentials, which also drops
	// the provider's --api-key runtime key.
	if m.opts.ModelRegistry != nil {
		if _, ok := m.opts.ModelRegistry.RuntimeAPIKey(provider); ok {
			m.opts.ModelRegistry.RemoveRuntimeAPIKey(provider)
			deleted = true
		}
	}
	// upstream: packages/coding-agent/src/core/model-runtime.ts:logout synchronizes after every logout; a failure keeps the committed removal.
	if runtime := m.opts.RequestAuthRuntime; runtime != nil {
		if err := runtime.SynchronizeCredentialState(ctx, provider, CredentialSynchronizationLogout, nil); err != nil {
			return err
		}
	}
	if !deleted {
		m.showStatus(fmt.Sprintf("No credentials stored for %q.", provider))
		return nil
	}

	m.updateProviderInfo()
	m.tuiInst.Render()
	return nil
}

// applyEditorMaxVisible sets the editor's max visible visual-line cap
// to `max(5, floor(terminalRows * 0.3))`, matching upstream editor.ts
// (.upstream/v0.69.0/packages/tui/src/components/editor.ts:425).
// Called on startup and SIGWINCH.
func (m *InteractiveMode) applyEditorMaxVisible() {
	if m.editor == nil || m.tuiInst == nil {
		return
	}
	rows := m.tuiInst.Height()
	if rows <= 0 {
		rows = 30
	}
	cap := max(rows*30/100, 5)
	m.editor.SetMaxVisibleLines(cap)
}

// updateProviderInfo updates the footer from the available model snapshot or the active scope, including dynamically registered providers such as Radius. It does not refresh catalogs.
func (m *InteractiveMode) updateProviderInfo() {
	if m.statusLine == nil {
		return
	}
	items := m.availableModelItems()
	if scoped := m.scopedModelItems(items); len(scoped) > 0 {
		items = scoped
	}
	providers := make(map[string]struct{})
	for _, item := range items {
		providers[item.Provider] = struct{}{}
	}
	m.statusLine.SetProviderCount(len(providers))

	m.statusLine.SetUsingSubscription(m.footerUsingSubscription(m.opts.Model))
}

// footerUsingSubscription reports whether the model uses subscription-backed
// auth. No provider authenticates by OAuth any more, so none does.
func (m *InteractiveMode) footerUsingSubscription(*ai.Model) bool { return false }

// newFooter builds the footer bound to the session's stored usage totals and
// to the active model's subscription marker.
func (m *InteractiveMode) newFooter() *FooterComponent {
	footer := NewFooterComponentForSession(m, NewFooterDataProvider())
	footer.SetSubscriptionResolver(m.footerUsingSubscription)
	footer.SetModel(m.opts.Model)
	footer.SetThinkingLevel(m.sessionThinkingLevel())
	return footer
}

// SessionManager is the current session's log (AgentSession.sessionManager); the mode is the footer's session so that the footer follows a
// Session replacement.
func (m *InteractiveMode) SessionManager() *Session { return m.currentSession() }

// RoutedModelSelection reads the physical model the current session's latest response was routed to (AgentSession.routedModel).
func (m *InteractiveMode) RoutedModelSelection() *RoutedModelSelection {
	if handle, ok := m.opts.SessionHandle.(routedModelHandle); ok {
		return handle.RoutedModelSelection()
	}
	return nil
}

// footerUsageTotals reads the current session's all-entry usage totals.
func (m *InteractiveMode) footerUsageTotals() footerUsageTotals {
	session := m.currentSession()
	if session == nil {
		return footerUsageTotals{}
	}
	return session.FooterUsageTotals()
}

// OpenBrowser opens target in the platform browser. The launch is best-effort, as upstream's: callers still present the target to the user, so a launcher failure is not reported.
// Ports packages/coding-agent/src/utils/open-browser.ts
func OpenBrowser(target string) { _ = openBrowser(target) }

// browserCommand is the launcher command of upstream's openBrowser: no shell, the target as one argument, and Node's
// spawn option `detached: true` (see detachLauncher) with the standard files on the NUL device (`stdio: "ignore"`).
// Ports packages/coding-agent/src/utils/open-browser.ts
func browserCommand(target string) *exec.Cmd {
	command := exec.Command("xdg-open", target)
	command.Dir = "/"
	nodespawn.SetProgram(command)
	detachLauncher(command)
	return command
}

// routedModelHandle is implemented by a session handle whose session can route a virtual model selection.
type routedModelHandle interface {
	RoutedModelSelection() *RoutedModelSelection
}

// SessionManager is the current session's log (AgentSession.sessionManager); the mode is the footer's session so that the footer follows a
// Session replacement.

var openBrowser = func(target string) error {
	command := browserCommand(target)
	if err := command.Start(); err != nil {
		return err
	}
	go func() { _ = command.Wait() }()
	return nil
}
