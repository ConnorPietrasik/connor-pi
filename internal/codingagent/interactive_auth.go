package codingagent

// Ports packages/coding-agent/src/modes/interactive/interactive-mode.ts (showOAuthSelector, showLoginDialog, updateAvailableProviderCount, footer wiring).

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/nodespawn"
	"github.com/Pi-in-Go/PiG/internal/sortx"
	"github.com/Pi-in-Go/PiG/tui"
)

// catalogProviderName is the name of a catalog provider (providers/<id>.ts), or "" for a provider outside the catalog, whose name its registration or OAuth flow declares.
func catalogProviderName(id string) string {
	if slices.Contains(ai.GeneratedProviders, id) {
		return ai.ProviderDisplayName(id)
	}
	return ""
}

// composedLoginProvider returns the request runtime's composition of a provider, or nil when the runtime does not compose it. Upstream lists login options from the runtime's providers (interactive-mode.ts:5712-5745), so the composition is the authority for the auth methods and name of a provider it composes.
func (m *InteractiveMode) composedLoginProvider(id string) *RuntimeProvider {
	runtime := m.opts.RequestAuthRuntime
	if runtime == nil {
		return nil
	}
	providers := runtime.GetProviders()
	if index := slices.IndexFunc(providers, func(composed *RuntimeProvider) bool { return composed.ID == id }); index >= 0 {
		return providers[index]
	}
	return nil
}

// oauthProviderList returns the API-key auth providers available to /login
// and /logout. Every provider authenticates with an API key, so the list is
// the composed providers (models.json and native registrations) that have an
// API-key method.
func (m *InteractiveMode) oauthProviderList(mode string, includeStatus ...bool) []tui.OAuthProvider {
	if mode == "logout" {
		providers, _ := m.getLogoutProviderOptions()
		return providers
	}
	var ids []string
	seen := make(map[string]bool)
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if runtime := m.opts.RequestAuthRuntime; runtime != nil {
		for _, composed := range runtime.GetProviders() {
			add(composed.ID)
		}
	}
	if registry := m.opts.ModelRegistry; registry != nil {
		for _, id := range registry.GetRegisteredProviderIDs() {
			add(id)
		}
		registry.mu.RLock()
		if registry.config != nil {
			for id := range registry.config.Providers {
				add(id)
			}
		}
		registry.mu.RUnlock()
	}
	var all []tui.OAuthProvider
	for _, id := range ids {
		if ai.ProviderStripped(id) {
			continue
		}
		auth := m.providerAuth(id)
		if auth.APIKey == nil {
			continue
		}
		name := id
		if composed := m.composedLoginProvider(id); composed != nil && composed.Name != "" {
			name = composed.Name
		}
		if registry := m.opts.ModelRegistry; registry != nil {
			if display := registry.GetProviderDisplayName(id); display != "" {
				name = display
			}
		}
		all = append(all, tui.OAuthProvider{ID: id, Name: name, AuthType: "api_key", Method: auth.APIKey})
	}
	all = m.withNativeAPIKeyProviders(all)
	sortx.Func(all, func(a, b tui.OAuthProvider) int {
		return strings.Compare(a.Name, b.Name)
	})
	if len(includeStatus) > 0 && !includeStatus[0] {
		return all
	}
	auth, err := ai.NewAuthStorage(filepath.Join(m.opts.AgentDir, "auth.json"))
	if err != nil {
		return all
	}
	creds, err := auth.Load()
	if err != nil {
		return all
	}
	for i := range all {
		if c, ok := creds[all[i].ID]; ok {
			switch {
			case m.opts.ModelRegistry != nil:
				status := m.opts.ModelRegistry.GetProviderAuthStatus(all[i].ID)
				all[i].Status = authSelectorStatus(status, false)
			case c.Type == ai.CredentialAPIKey:
				if !storedAPIKeyResolvesWithoutNewCommand(c.Key, c.Env) {
					all[i].Status = tui.AuthSelectorStatusUnresolved()
				} else {
					all[i].Status = &ai.AuthCheck{Type: c.Type, Source: string(ai.AuthSourceStored)}
				}
			default:
				all[i].Status = &ai.AuthCheck{Type: c.Type, Source: string(ai.AuthSourceStored)}
			}
		}
		if all[i].Status == nil {
			status := auth.GetAuthStatus(all[i].ID)
			status.Configured = status.Source != ""
			if m.opts.ModelRegistry != nil {
				status = m.opts.ModelRegistry.GetProviderAuthStatus(all[i].ID)
			}
			all[i].Status = authSelectorStatus(status, false)
		}
	}
	return all
}

func (m *InteractiveMode) maskSecretInput() bool {
	if m.opts.SettingsManager != nil {
		return m.opts.SettingsManager.Get().GetMaskSecretInput()
	}
	return m.opts.Settings.GetMaskSecretInput()
}

func (m *InteractiveMode) newLoginDialog(name string, cancel func(), titleOverride ...string) *tui.LoginDialogComponent {
	dialog := tui.NewLoginDialogComponent(m.tuiInst, name, func(bool, string) {
		if cancel != nil {
			cancel()
		}
	}, "", titleOverride...)
	dialog.SetMaskSecretInput(m.maskSecretInput())
	dialog.SetCopyToClipboard(copyToClipboard, m.requestRender)
	dialog.SetOpenBrowser(OpenBrowser)
	return dialog
}

// reportLoginBlocked reports the login dialog as blocked on the user until the returned function runs (interactive-mode.ts:6321, :6334).
func (m *InteractiveMode) reportLoginBlocked(providerName string) func() {
	m.programStatusReporter().SetBlocked("login", &BlockedStatus{Kind: tui.ProgramStatusKindAuth, Message: "Log in to " + providerName})
	return func() { m.programStatusReporter().SetBlocked("login", nil) }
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
		m.showStatus(fmt.Sprintf("No credentials stored for %q. Use /login first.", provider))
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

// routedModelHandle is implemented by a session handle whose session can route a virtual model selection.
type routedModelHandle interface {
	RoutedModelSelection() *RoutedModelSelection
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

// notifyAuthDialog shows a login event in the dialog, as Pi's notifyAuthDialog does (interactive-mode.ts:6302-6313): an auth URL with its instructions, opened in the browser as Pi's showAuth does (login-dialog.ts:97-111); a device code and a waiting line; an info message with its links; a progress line.
func notifyAuthDialog(dlg *tui.LoginDialogComponent, event ai.AuthEvent) {
	switch e := event.(type) {
	case ai.AuthURLEvent:
		dlg.ShowAuth(e.URL, e.Instructions)
		if target := tui.LoginBrowserTarget(e.URL); target != "" && !parityHarnessEnabled() {
			_ = openBrowser(target)
		}
	case ai.AuthDeviceCodeEvent:
		info := tui.OAuthDeviceCodeInfo{UserCode: e.UserCode, VerificationURI: e.VerificationURI, OpenBrowserOnConfirm: e.OpenBrowserOnConfirm, CopyCodeOnConfirm: e.CopyCodeOnConfirm}
		if e.IntervalSeconds != nil {
			info.IntervalSeconds = *e.IntervalSeconds
		}
		if e.ExpiresInSeconds != nil {
			info.ExpiresInSeconds = *e.ExpiresInSeconds
		}
		showDeviceCode(dlg, info)
	case ai.AuthInfoEvent:
		links := make([]tui.AuthInfoLink, len(e.Links))
		for i, link := range e.Links {
			links[i] = tui.AuthInfoLink{Label: link.Label, URL: link.URL}
		}
		dlg.ShowInfo(e.Message, links, false)
	case ai.AuthProgressEvent:
		dlg.ShowProgress(e.Message)
	}
}

// showDeviceCode shows a device-code login and waits, as Pi's notifyAuthDialog does for a device_code event (interactive-mode.ts:6112-6114). Pi opens a browser only for an auth URL, never for a device code.
func showDeviceCode(dlg *tui.LoginDialogComponent, info tui.OAuthDeviceCodeInfo) {
	dlg.ShowDeviceCode(info)
	dlg.ShowWaiting("Waiting for authentication...")
}

// OpenBrowser opens target in the platform browser. The launch is best-effort, as upstream's: callers still present the target to the user, so a launcher failure is not reported.
// Ports packages/coding-agent/src/utils/open-browser.ts
func OpenBrowser(target string) { _ = openBrowser(target) }

// browserCommand is the launcher command of upstream's openBrowser: no shell, the target as one argument, and Node's
// spawn option `detached: true` (see detachLauncher) with the standard files on the NUL device (`stdio: "ignore"`).
// On Windows cmd /c start would re-parse &, |, ^ in the URL, truncating OAuth URLs and running commands carried by a
// server-supplied device-code URI, so rundll32 receives the URL as one argument.
// Ports packages/coding-agent/src/utils/open-browser.ts
func browserCommand(target string) *exec.Cmd {
	var cmd string
	var args []string
	switch runtime.GOOS {
	case "darwin":
		cmd = "open"
		args = []string{target}
	case "windows":
		cmd = "rundll32"
		args = []string{"url.dll,FileProtocolHandler", target}
	default: // linux, freebsd, etc.
		cmd = "xdg-open"
		args = []string{target}
	}

	command := exec.Command(cmd, args...)
	command.Dir = "/"
	// Upstream's spawn finds the launcher with libuv's search on Windows.
	nodespawn.SetProgram(command)
	detachLauncher(command)
	return command
}

// openBrowser starts the launcher and leaves it running on its own: it is detached from PiG's session or process
// group, so a terminal interrupt aimed at PiG does not reach it, and it is reaped when it exits (upstream's `unref`).
// A launcher that cannot start returns its error, which callers drop because they still present the target.
var openBrowser = func(target string) error {
	command := browserCommand(target)
	if err := command.Start(); err != nil {
		return err
	}
	go func() { _ = command.Wait() }()
	return nil
}

// finalizeRunningTools freezes every tool component still in ToolStateRunning,
// stopping its live "Elapsed X.Xs" footer from recomputing time.Since(start) on
// every subsequent render. While a tool block stays running after it has
// scrolled above the viewport, each recompute changes a line the differential
// renderer cannot reach in place, forcing a full clearing repaint (the flicker
// seen after aborting a long-running tool). Called from the Esc abort dispatch
// and from agent_end; idempotent because FinalizeAborted no-ops once a tool is
// terminal, and a genuine ToolExecutionEnd arriving later still overwrites the
// frozen placeholder with the real result via SetResult.

// saveLoginCredential stores the credential a login produced as Pi's Models.login does, through credentials.modify (pi-ai models.ts:593-610): the cancellable auth lock waits up to 30 seconds for another process's lock and ignores a failed release.
func saveLoginCredential(ctx context.Context, auth *ai.AuthStorage, providerID string, credential ai.Credential) error {
	_, err := auth.Modify(ctx, providerID, func(*ai.Credential) (*ai.Credential, error) { return &credential, nil })
	return err
}

// loginDeviceID is the installation's device ID, which Pi passes to every login (interactive-mode.ts:6297) and Sign in
// with ChatGPT sends as its agent host ID.
func (m *InteractiveMode) loginDeviceID() string {
	if m.opts.SettingsManager == nil {
		return ""
	}
	return m.opts.SettingsManager.GetOrCreateDeviceID()
}

// authSelectorStatus is a login option's status: nil unless auth is configured, typed by whether the provider uses OAuth and
// sourced from the status label, else its source (interactive-mode.ts:5790-5796). It returns an untyped nil, not a nil pointer in the interface.
func authSelectorStatus(status ai.AuthStatus, usingOAuth bool) tui.AuthCheck {
	if !status.Configured {
		if status.Source == ai.AuthSourceStored {
			return tui.AuthSelectorStatusUnresolved()
		}
		return nil
	}
	check := &ai.AuthCheck{Type: ai.CredentialAPIKey, Source: status.Label}
	if usingOAuth {
		check.Type = ai.CredentialOAuth
	}
	if check.Source == "" {
		check.Source = string(status.Source)
	}
	return check
}
