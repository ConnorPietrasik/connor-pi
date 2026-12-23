package ai

// Ports packages/ai/src/utils/identity.ts.

import (
	"encoding/json"
	"errors"
	"runtime"
	"strings"

	"github.com/Pi-in-Go/PiG/internal/coding/pigidentity"
)

// UserAgentMode is the `User-Agent` sent to providers: UserAgentDetailed, UserAgentShort, or UserAgentCustom(value) (upstream's `"short" | "detailed" | { custom: string }`). The zero value is not a mode; ClientIdentity.UserAgent is nil when the mode is omitted.
//
// pig divergence (D65): detailed is `pig/<version> (<platform> <release>; <arch>)` and short is `pig`, where upstream sends `pi/<version> (<platform>; <runtime>; <arch>)` and `pi`.
type UserAgentMode struct {
	kind   userAgentKind
	custom string
}

type userAgentKind uint8

const (
	userAgentKindDetailed userAgentKind = iota
	userAgentKindShort
	userAgentKindCustom
)

var (
	// UserAgentDetailed is the version and platform form: the `"detailed"` mode.
	UserAgentDetailed = UserAgentMode{kind: userAgentKindDetailed}
	// UserAgentShort is the product name alone: the `"short"` mode.
	UserAgentShort = UserAgentMode{kind: userAgentKindShort}
)

// UserAgentCustom is the `{ custom }` mode: the given value is the `User-Agent`.
func UserAgentCustom(value string) UserAgentMode {
	return UserAgentMode{kind: userAgentKindCustom, custom: value}
}

// Custom reports the value of a custom mode.
func (mode UserAgentMode) Custom() (string, bool) {
	return mode.custom, mode.kind == userAgentKindCustom
}

// MarshalJSON writes `"short"`, `"detailed"` or `{"custom":"..."}`.
func (mode UserAgentMode) MarshalJSON() ([]byte, error) {
	switch mode.kind {
	case userAgentKindShort:
		return []byte(`"short"`), nil
	case userAgentKindCustom:
		return json.Marshal(struct { //perf:ok a persisted identity is encoded once per save, not per request
			Custom string `json:"custom"`
		}{mode.custom})
	}
	return []byte(`"detailed"`), nil
}

// UnmarshalJSON reads the forms MarshalJSON writes.
func (mode *UserAgentMode) UnmarshalJSON(data []byte) error {
	var name string
	if json.Unmarshal(data, &name) == nil {
		switch name {
		case "short":
			*mode = UserAgentShort
		case "detailed":
			*mode = UserAgentDetailed
		default:
			return errors.New(`ai: user agent mode must be "short", "detailed" or { "custom": string }`)
		}
		return nil
	}
	var object struct {
		Custom *string `json:"custom"`
	}
	if err := json.Unmarshal(data, &object); err != nil || object.Custom == nil {
		return errors.New(`ai: user agent mode must be "short", "detailed" or { "custom": string }`)
	}
	*mode = UserAgentCustom(*object.Custom)
	return nil
}

// ClientAttribution is the attribution config carried by a ClientIdentity. This fork sends no provider attribution headers; the fields are kept for config compatibility.
type ClientAttribution struct {
	// Name is the app name: OpenRouter app title, NVIDIA invoke origin (first letter upper-cased), OpenCode client.
	Name string `json:"name"`
	// URL is the app URL: OpenRouter `HTTP-Referer`, the app's identity in OpenRouter's rankings, grouped by origin.
	URL string `json:"url"`
	// Categories are the app categories, e.g. `["cli-agent"]`: OpenRouter `X-OpenRouter-Categories`, comma-separated.
	Categories []string `json:"categories,omitzero"`
}

// PiAttribution is the attribution used by the agent loop, durable Harness and coding agent (upstream PI_ATTRIBUTION).
//
// pig divergence (D26): the values are PiG's brand (internal/coding/pigidentity), not pi's `{ name: "pi", url: "https://pi.dev", categories: ["cli-agent"] }`.
var PiAttribution = ClientAttribution{Name: pigidentity.AttributionName, URL: pigidentity.AttributionURL, Categories: []string{pigidentity.AttributionCategory}}

// ClientIdentity is how requests identify the calling app to providers. Every field is optional; absent fields use the defaults: a detailed `User-Agent` with this package's version and no attribution headers. It encodes as plain JSON.
type ClientIdentity struct {
	// UserAgent is the `User-Agent` mode. Nil is `"detailed"`.
	UserAgent *UserAgentMode `json:"userAgent,omitempty"`
	// Attribution is the provider attribution. Nil with AttributionNull false sends none; AttributionNull is upstream's `null`, which also turns off attribution set by a merged identity.
	Attribution *ClientAttribution `json:"attribution,omitempty"`
	// AttributionNull is `attribution: null`.
	AttributionNull bool `json:"-"`
	// Version is the version in the detailed `User-Agent`. Nil is ProductVersion.
	Version *string `json:"version,omitempty"`
}

// MarshalJSON writes an explicit null attribution as `"attribution": null`.
func (identity ClientIdentity) MarshalJSON() ([]byte, error) {
	type plain ClientIdentity
	if !identity.AttributionNull {
		return json.Marshal(plain(identity)) //perf:ok a persisted identity is encoded once per save, not per request
	}
	return json.Marshal(struct { //perf:ok a persisted identity is encoded once per save, not per request
		plain
		Attribution *ClientAttribution `json:"attribution"`
	}{plain: plain(identity)})
}

// UnmarshalJSON reads an explicit `"attribution": null` as AttributionNull.
func (identity *ClientIdentity) UnmarshalJSON(data []byte) error {
	type plain ClientIdentity
	var decoded struct {
		plain
		Attribution json.RawMessage `json:"attribution"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*identity = ClientIdentity(decoded.plain)
	switch trimmed := strings.TrimSpace(string(decoded.Attribution)); trimmed {
	case "":
	case "null":
		identity.AttributionNull = true
	default:
		identity.Attribution = new(ClientAttribution)
		return json.Unmarshal(decoded.Attribution, identity.Attribution)
	}
	return nil
}

// ClientIdentityTarget is the provider and endpoint a request goes to.
type ClientIdentityTarget struct {
	Provider string
	BaseURL  string
}

const (
	nvidiaNIMHost = "integrate.api.nvidia.com"
	openCodeHost  = "opencode.ai"
)

// MergeClientIdentity merges identities field by field; later sources win and omitted fields are skipped. It returns nil when every source is nil.
func MergeClientIdentity(sources ...*ClientIdentity) *ClientIdentity {
	var merged *ClientIdentity
	for _, source := range sources {
		if source == nil {
			continue
		}
		next := ClientIdentity{}
		if merged != nil {
			next = *merged
		}
		if source.UserAgent != nil {
			next.UserAgent = source.UserAgent
		}
		if source.Attribution != nil || source.AttributionNull {
			next.Attribution, next.AttributionNull = source.Attribution, source.AttributionNull
		}
		if source.Version != nil {
			next.Version = source.Version
		}
		merged = &next
	}
	return merged
}

// GetClientVersion is the version in the detailed `User-Agent`.
func GetClientVersion(identity *ClientIdentity) string {
	if identity != nil && identity.Version != nil {
		return *identity.Version
	}
	return ProductVersion
}

// FormatUserAgent is the `User-Agent` value of an identity.
//
// pig divergence (D65): see UserAgentMode.
func FormatUserAgent(identity *ClientIdentity) string {
	mode := UserAgentDetailed
	if identity != nil && identity.UserAgent != nil {
		mode = *identity.UserAgent
	}
	switch mode.kind {
	case userAgentKindCustom:
		return mode.custom
	case userAgentKindShort:
		return pigidentity.UserAgentProduct
	}
	return pigidentity.UserAgentProduct + "/" + GetClientVersion(identity) + " (" + runtime.GOOS + " " + userAgentRelease.get() + "; " + piUserAgentArch(runtime.GOARCH) + ")"
}

// GetAttributionHeaders returns no provider attribution headers: this fork
// sends only the User-Agent, whatever the target or attribution config.
func GetAttributionHeaders(_ ClientIdentityTarget, _ *ClientIdentity) map[string]string {
	return map[string]string{}
}

// GetIdentityHeaders are the default headers an identity adds to a request:
// just `User-Agent`. APIs apply them below model, provider, and request
// headers, so configured headers override them and null request headers
// remove them.
func GetIdentityHeaders(_ ClientIdentityTarget, identity *ClientIdentity) map[string]string {
	return map[string]string{"User-Agent": FormatUserAgent(identity)}
}

// identityHeaderPairs are the GetIdentityHeaders members: `User-Agent`.
func identityHeaderPairs(_ ClientIdentityTarget, identity *ClientIdentity) [][2]string {
	return [][2]string{{"User-Agent", FormatUserAgent(identity)}}
}

// applyIdentityHeaders sets the identity's default headers of a request
// before model, provider and request headers.
func applyIdentityHeaders(header interface{ Set(key, value string) }, _ ClientIdentityTarget, identity *ClientIdentity) {
	for name, value := range GetIdentityHeaders(ClientIdentityTarget{}, identity) {
		header.Set(name, value)
	}
}

// identityProviderHeaders are an identity's default headers as the lowest
// source of a ProviderHeaders merge.
func identityProviderHeaders(_ ClientIdentityTarget, identity *ClientIdentity) ProviderHeaders {
	return ProviderHeadersFromStrings(GetIdentityHeaders(ClientIdentityTarget{}, identity))
}
