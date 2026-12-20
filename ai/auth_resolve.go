package ai

// Request-auth resolution. Mirrors upstream packages/ai/src/auth/types.ts
// (ModelAuth, AuthResult, AuthCheck, AuthContext, ApiKeyAuth, OAuthAuth,
// ProviderAuth), packages/ai/src/auth/resolve.ts (resolveProviderAuth,
// ModelsError), packages/ai/src/auth/context.ts (defaultProviderAuthContext)
// and the checkAuth/getAuth paths of packages/ai/src/models.ts.

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"strings"

	"github.com/Pi-in-Go/PiG/internal/jsstring"
)

// ModelAuth is request auth for a single model request. Mirrors upstream
// ModelAuth.
type ModelAuth struct {
	APIKey  string
	Headers ProviderHeaders
	BaseURL string
}

// AuthResult is the result of resolving auth for a provider or model.
type AuthResult struct {
	Auth ModelAuth
	// Env holds provider-scoped environment/config values resolved from the
	// credential and ambient context.
	Env map[string]string
	// Source is a status label such as "OPENAI_API_KEY" or "OAuth".
	Source string
	// SourcePresent preserves an explicitly empty source received over JSON.
	SourcePresent bool `json:"-"`
}

func (r *AuthResult) UnmarshalJSON(data []byte) error {
	type plain AuthResult
	var decoded plain
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	_, decoded.SourcePresent = fields["source"]
	*r = AuthResult(decoded)
	return nil
}

// AuthCheck reports that auth is configured without resolving it.
type AuthCheck struct {
	Source string
	Type   CredentialType
}

// AuthCheckType is the credential type the check found, "oauth" or "api_key" (the provider selector compares it with the option's auth type).
func (c *AuthCheck) AuthCheckType() string { return string(c.Type) }

// AuthCheckSource is where the configured auth comes from, as the provider selector prints it.
func (c *AuthCheck) AuthCheckSource() string { return c.Source }

// AuthContext is environment access for auth resolution. Env reports a
// value only when it is set and not blank.
type AuthContext struct {
	Env        func(name string) (string, bool)
	FileExists func(path string) bool
}

// DefaultProviderAuthContext reads process environment variables and checks files on disk. It treats ECMAScript-trimmed empty values as absent without trimming nonblank values. Mirrors upstream defaultProviderAuthContext.
func DefaultProviderAuthContext() AuthContext {
	return AuthContext{
		Env: func(name string) (string, bool) {
			value, ok := os.LookupEnv(name)
			if !ok || trimJSWhitespace(value) == "" {
				return "", false
			}
			return value, true
		},
		FileExists: func(path string) bool {
			if strings.HasPrefix(path, "~") {
				home, err := os.UserHomeDir()
				if err != nil {
					return false
				}
				path = home + path[1:]
			}
			_, err := os.Stat(path)
			return err == nil
		},
	}
}

// APIKeyAuthInput is the input to APIKeyAuth.Check and APIKeyAuth.Resolve.
// Credential is the stored api_key credential, if any.
type APIKeyAuthInput struct {
	Ctx        AuthContext
	Credential *Credential
}

// APIKeyAuth resolves stored-key and ambient API-key auth. Check is an
// optional side-effect-free availability check; without it availability is
// checked by resolving. Resolve returns nil when auth is not configured.
type APIKeyAuth struct {
	Name string
	// Login performs provider-owned setup. Nil denotes ambient-only authentication.
	Login   func(context.Context, AuthInteraction) (Credential, error)
	Check   func(ctx context.Context, input APIKeyAuthInput) (*AuthCheck, error)
	Resolve func(ctx context.Context, input APIKeyAuthInput) (*AuthResult, error)
}

// AuthMethodName is the method's display name, which the provider selector searches (oauth-selector.ts:136 `provider.method?.name`).
func (a *APIKeyAuth) AuthMethodName() string { return a.Name }

// LoginOptions is app-supplied context for Models.Login.
type LoginOptions struct {
	// GetDeviceID returns the stable ID of this app installation, for example sent to OpenAI as its agent host ID.
	// Login flows call it only when they need it, so apps can create the ID on first use; it must return the same ID on
	// every later call. Nil means the app supplies none.
	GetDeviceID func() string
	// AgentName is the name this app introduces itself with during login, for example OpenAI's agent name hint and the Codex originator. Nil means the flow's own default; an empty name is kept as given (auth/types.ts:206-213).
	AgentName *string
}

// ProviderAuth lists the auth methods a provider supports: API keys only.
type ProviderAuth struct {
	APIKey *APIKeyAuth
}

// AuthResolutionOverrides mirrors upstream AuthResolutionOverrides.
type AuthResolutionOverrides struct {
	APIKey *string
	Env    map[string]string
}

// ModelsErrorCode mirrors upstream ModelsErrorCode.
type ModelsErrorCode string

const (
	ModelsErrorModelSource     ModelsErrorCode = "model_source"
	ModelsErrorModelValidation ModelsErrorCode = "model_validation"
	ModelsErrorProvider        ModelsErrorCode = "provider"
	ModelsErrorStream          ModelsErrorCode = "stream"
	ModelsErrorAuth            ModelsErrorCode = "auth"
)

// ModelsError is a coded model-collection failure. Its message carries the
// cause's detail because callers surface only the message.
type ModelsError struct {
	Code    ModelsErrorCode
	Message string
	Cause   error
}

// Name is the upstream `name` property.
func (*ModelsError) Name() string { return "ModelsError" }

// NewModelsError mirrors the upstream ModelsError constructor, including ECMAScript trimming of the cause detail.
func NewModelsError(code ModelsErrorCode, message string, cause error) *ModelsError {
	if cause != nil {
		if detail := trimJSWhitespace(FormatThrownValue(cause)); detail != "" && !strings.Contains(message, detail) {
			message = message + ": " + detail
		}
	}
	e := &ModelsError{Code: code, Message: message, Cause: cause}
	return e
}

func (e *ModelsError) Error() string { return e.Message }

func (e *ModelsError) Unwrap() error { return e.Cause }

func ResolveProviderAuth(ctx context.Context, providerID string, auth ProviderAuth, credentials CredentialStore, authContext AuthContext, overrides AuthResolutionOverrides) (*AuthResult, error) {
	if ctx.Err() != nil {
		// resolve.ts:53 signal.throwIfAborted() throws the signal's reason: "This operation was aborted" for a plain abort().
		return nil, AbortReason(ctx)
	}
	requestContext := authContext
	if overrides.Env != nil {
		requestContext = overlayEnvAuthContext(authContext, overrides.Env)
	}
	if overrides.APIKey != nil && auth.APIKey != nil {
		return resolveAPIKey(ctx, requestContext, auth.APIKey, providerID, &Credential{Type: CredentialAPIKey, Key: *overrides.APIKey, Env: overrides.Env})
	}
	stored, err := readProviderCredential(ctx, credentials, providerID)
	if err != nil {
		return nil, err
	}
	if stored != nil {
		// A stored OAuth credential has no handler any more: it is unconfigured.
		if stored.Type == CredentialAPIKey && auth.APIKey != nil {
			credential := stored
			if overrides.Env != nil {
				merged := cloneCredential(*stored)
				if merged.Env == nil {
					merged.Env = map[string]string{}
				}
				maps.Copy(merged.Env, overrides.Env)
				credential = &merged
			}
			return resolveAPIKey(ctx, requestContext, auth.APIKey, providerID, credential)
		}
		return nil, nil
	}
	if auth.APIKey == nil {
		return nil, nil
	}
	return resolveAPIKey(ctx, requestContext, auth.APIKey, providerID, nil)
}

// CheckProviderAuth reports whether a provider's auth is configured without
// running request-time work where a check exists.
// Mirrors upstream Models.checkAuth for a known provider.
func CheckProviderAuth(ctx context.Context, providerID string, auth ProviderAuth, credentials CredentialStore, authContext AuthContext) (*AuthCheck, error) {
	if ctx.Err() != nil {
		return nil, AbortReason(ctx)
	}
	credential, err := readProviderCredential(ctx, credentials, providerID)
	if err != nil {
		return nil, err
	}
	if credential != nil && credential.Type == CredentialOAuth {
		// A stored OAuth credential has no handler any more: it is unconfigured.
		return nil, nil
	}
	if auth.APIKey == nil {
		return nil, nil
	}
	if auth.APIKey.Check != nil {
		input := APIKeyAuthInput{Ctx: authContext}
		if credential != nil && credential.Type == CredentialAPIKey {
			input.Credential = credential
		}
		check, err := auth.APIKey.Check(ctx, input)
		if err != nil {
			return nil, NewModelsError(ModelsErrorAuth, fmt.Sprintf("API key auth check failed for provider %s", providerID), err)
		}
		return check, nil
	}
	resolution, err := ResolveProviderAuth(ctx, providerID, auth, credentials, authContext, AuthResolutionOverrides{})
	if err != nil || resolution == nil {
		return nil, err
	}
	return &AuthCheck{Source: resolution.Source, Type: CredentialAPIKey}, nil
}

func overlayEnvAuthContext(base AuthContext, env map[string]string) AuthContext {
	return AuthContext{
		Env: func(name string) (string, bool) {
			if value := env[name]; value != "" {
				return value, true
			}
			return base.Env(name)
		},
		FileExists: base.FileExists,
	}
}

// ModifyCredentialDetached is credentials.Modify with ctx bounding only the wait for the store's lock: once fn starts, a cancelled ctx neither stops fn's store write nor discards its result. A ctx that ended before fn started returns [AbortReason].
func ModifyCredentialDetached(ctx context.Context, credentials CredentialStore, providerID string, fn func(current *Credential) (*Credential, error)) (*Credential, error) {
	lockWait, cancelLockWait := context.WithCancelCause(context.WithoutCancel(ctx))
	defer cancelLockWait(nil)
	stopLockWait := context.AfterFunc(ctx, func() { cancelLockWait(context.Cause(ctx)) })
	defer stopLockWait()
	return credentials.Modify(lockWait, providerID, func(current *Credential) (*Credential, error) {
		stopLockWait()
		if err := ctx.Err(); err != nil {
			return nil, AbortReason(ctx)
		}
		return fn(current)
	})
}

func resolveAPIKey(ctx context.Context, authContext AuthContext, apiKey *APIKeyAuth, providerID string, credential *Credential) (*AuthResult, error) {
	if apiKey.Resolve == nil {
		if credential != nil && credential.Key != "" {
			return &AuthResult{Auth: ModelAuth{APIKey: credential.Key}, Source: "stored credential"}, nil
		}
		return nil, nil
	}
	result, err := apiKey.Resolve(ctx, APIKeyAuthInput{Ctx: authContext, Credential: credential})
	if err != nil {
		return nil, NewModelsError(ModelsErrorAuth, fmt.Sprintf("API key auth failed for provider %s", providerID), err)
	}
	return result, nil
}

func readProviderCredential(ctx context.Context, credentials CredentialStore, providerID string) (*Credential, error) {
	credential, err := credentials.Read(ctx, providerID)
	if err != nil {
		return nil, NewModelsError(ModelsErrorAuth, fmt.Sprintf("Credential store read failed for %s", providerID), err)
	}
	return credential, nil
}

// MergeProviderHeaders overlays override onto base, replacing headers
// case-insensitively. Mirrors upstream mergeHeaders in models.ts.
func MergeProviderHeaders(base, override ProviderHeaders) ProviderHeaders {
	if base == nil && override == nil {
		return nil
	}
	merged := make(ProviderHeaders, len(base)+len(override))
	maps.Copy(merged, base)
	for name, value := range override {
		lowerName := jsstring.ToLower(name)
		for existing := range merged {
			if jsstring.ToLower(existing) == lowerName {
				delete(merged, existing)
			}
		}
		merged[name] = value
	}
	return merged
}
