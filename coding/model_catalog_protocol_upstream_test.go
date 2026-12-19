package coding

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Ports .upstream/v0.99.2/packages/coding-agent/test/model-catalog-protocol.test.ts (1 case, regression test for #9099).
//
// Upstream imports the catalog selection that pi.dev performs from scripts/model-catalog-protocol.ts, a file copied verbatim between
// the pi and pi.dev repositories. PiG has no pi.dev server, so the functions the stand-in server uses are ported below as test
// support, with the same regular expressions and ordering rules (scripts/model-catalog-protocol.ts:30-260).

const (
	modelCatalogSchemaVersion = 1
	modelCatalogPrefix        = "models/v1"
	modelCatalogIndexKey      = modelCatalogPrefix + "/index.json"
)

var (
	modelCatalogRevisionRE = regexp.MustCompile(`^sha256-[0-9a-f]{64}$`)
	piVersionRE            = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?(?:\+[0-9A-Za-z.-]+)?$`)
	piUserAgentRE          = regexp.MustCompile(`(?i)^pi/([^\s()]+)(?: \([^;()]+(?:;\s*[^;()]+(?:;\s*[^()]+)?)?\))?$`)
	modelTypeRE            = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	digitsRE               = regexp.MustCompile(`^\d+$`)
)

type modelCatalogIndexEntry struct {
	MinimumPiVersion string `json:"minimumPiVersion"`
	Revision         string `json:"revision"`
}

type modelCatalogIndex struct {
	SchemaVersion   int                      `json:"schemaVersion"`
	DefaultRevision string                   `json:"defaultRevision"`
	Catalogs        []modelCatalogIndexEntry `json:"catalogs"`
}

type modelCatalogRequest struct {
	kind           string // "catalog" or "invalid"
	piVersion      *string
	representation string
	err            string
}

func getModelCatalogProviderKey(revision, provider, representation string) string {
	suffix := ".json"
	if representation == "typed" {
		suffix = ".all.json"
	}
	return modelCatalogPrefix + "/revisions/" + revision + "/providers/" + provider + suffix
}

type parsedPiVersion struct {
	numbers    [3]int
	prerelease string
}

func parsePiVersion(version string) (parsedPiVersion, bool) {
	match := piVersionRE.FindStringSubmatch(strings.TrimSpace(version))
	if match == nil {
		return parsedPiVersion{}, false
	}
	var parsed parsedPiVersion
	for i := range 3 {
		number, err := strconv.Atoi(match[i+1])
		if err != nil || number > 1<<53-1 {
			return parsedPiVersion{}, false
		}
		parsed.numbers[i] = number
	}
	parsed.prerelease = match[4]
	return parsed, true
}

func comparePiVersions(left, right parsedPiVersion) int {
	for i := range 3 {
		if difference := left.numbers[i] - right.numbers[i]; difference != 0 {
			return difference
		}
	}
	if left.prerelease == right.prerelease {
		return 0
	}
	if left.prerelease == "" {
		return 1
	}
	if right.prerelease == "" {
		return -1
	}
	leftParts, rightParts := strings.Split(left.prerelease, "."), strings.Split(right.prerelease, ".")
	for i := range max(len(leftParts), len(rightParts)) {
		if i >= len(leftParts) {
			return -1
		}
		if i >= len(rightParts) {
			return 1
		}
		if leftParts[i] == rightParts[i] {
			continue
		}
		leftNumber, leftIsNumber := 0, digitsRE.MatchString(leftParts[i])
		rightNumber, rightIsNumber := 0, digitsRE.MatchString(rightParts[i])
		if leftIsNumber {
			leftNumber, _ = strconv.Atoi(leftParts[i])
		}
		if rightIsNumber {
			rightNumber, _ = strconv.Atoi(rightParts[i])
		}
		switch {
		case leftIsNumber && rightIsNumber:
			return leftNumber - rightNumber
		case leftIsNumber:
			return -1
		case rightIsNumber:
			return 1
		}
		return cmp.Compare(leftParts[i], rightParts[i])
	}
	return 0
}

// selectModelCatalog picks the entry with the highest minimum version that does not exceed piVersion (protocol.ts:selectModelCatalog).
func selectModelCatalog(index modelCatalogIndex, piVersion *string) *modelCatalogIndexEntry {
	if piVersion == nil {
		for i := range index.Catalogs {
			if index.Catalogs[i].Revision == index.DefaultRevision {
				return &index.Catalogs[i]
			}
		}
		return nil
	}
	requested, ok := parsePiVersion(*piVersion)
	if !ok {
		return nil
	}
	var selected *modelCatalogIndexEntry
	var selectedVersion parsedPiVersion
	for i := range index.Catalogs {
		minimum, ok := parsePiVersion(index.Catalogs[i].MinimumPiVersion)
		if !ok {
			panic("Invalid Pi version: " + index.Catalogs[i].MinimumPiVersion)
		}
		if comparePiVersions(minimum, requested) <= 0 && (selected == nil || comparePiVersions(minimum, selectedVersion) > 0) {
			selected, selectedVersion = &index.Catalogs[i], minimum
		}
	}
	return selected
}

// parseModelCatalogIndex validates an index read from storage (protocol.ts:parseModelCatalogIndex).
func parseModelCatalogIndex(value any) (modelCatalogIndex, error) {
	invalid := fmt.Errorf("Model catalog index is invalid: %s", modelCatalogIndexKey)
	data, err := json.Marshal(value)
	if err != nil {
		return modelCatalogIndex{}, err
	}
	var index modelCatalogIndex
	if err := json.Unmarshal(data, &index); err != nil || index.SchemaVersion != modelCatalogSchemaVersion || !modelCatalogRevisionRE.MatchString(index.DefaultRevision) || len(index.Catalogs) == 0 {
		return modelCatalogIndex{}, invalid
	}
	hasDefault := false
	for _, catalog := range index.Catalogs {
		if _, ok := parsePiVersion(catalog.MinimumPiVersion); !ok || !modelCatalogRevisionRE.MatchString(catalog.Revision) {
			return modelCatalogIndex{}, invalid
		}
		hasDefault = hasDefault || catalog.Revision == index.DefaultRevision
	}
	if !hasDefault {
		return modelCatalogIndex{}, invalid
	}
	return index, nil
}

// parseModelCatalogRequest decides how to answer a catalog request from its URL and User-Agent (protocol.ts:parseModelCatalogRequest).
func parseModelCatalogRequest(requestURL *url.URL, userAgent string) modelCatalogRequest {
	query := requestURL.Query()
	representation := "legacy"
	if types, present := query["types"]; present {
		if types[0] == "" || slices.ContainsFunc(strings.Split(types[0], ","), func(modelType string) bool { return !modelTypeRE.MatchString(modelType) }) {
			return modelCatalogRequest{kind: "invalid", err: "Invalid model types."}
		}
		representation = "typed"
	}
	piVersion, present := query["pi-version"]
	if !present {
		if match := piUserAgentRE.FindStringSubmatch(userAgent); match != nil {
			if _, ok := parsePiVersion(match[1]); ok {
				return modelCatalogRequest{kind: "catalog", piVersion: &match[1], representation: representation}
			}
		}
		return modelCatalogRequest{kind: "catalog", representation: representation}
	}
	if _, ok := parsePiVersion(piVersion[0]); !ok {
		return modelCatalogRequest{kind: "invalid", err: "Invalid Pi version."}
	}
	return modelCatalogRequest{kind: "catalog", piVersion: &piVersion[0], representation: representation}
}

// Ports .upstream/v0.99.2/packages/coding-agent/test/model-catalog-protocol.test.ts:17-53.
var (
	catalogLegacyRevision   = "sha256-" + strings.Repeat("a", 64)
	catalogMixedAPIRevision = "sha256-" + strings.Repeat("b", 64)
)

const catalogModelID = "openai/gpt-5-codex"

func catalogProtocolModels() (legacy, mixedAPI map[string]any) {
	common := func() map[string]any {
		return map[string]any{
			"id": catalogModelID, "name": "GPT-5 Codex", "provider": "openrouter", "reasoning": true, "input": []string{"text"},
			"cost":          map[string]any{"input": 3, "output": 15, "cacheRead": 0.3, "cacheWrite": 3.75},
			"contextWindow": 200_000, "maxTokens": 64_000,
		}
	}
	legacy = common()
	legacy["api"], legacy["baseUrl"] = "openai-completions", "https://openrouter.ai/api/v1"
	mixedAPI = common()
	mixedAPI["api"], mixedAPI["baseUrl"] = "openai-responses", "https://openrouter.ai/api"
	return legacy, mixedAPI
}

type catalogRoundTripper func(*http.Request) (*http.Response, error)

func (f catalogRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

// Ports scripts/model-catalog-protocol.test.ts "serves Pi user agents the catalog for their version" (62752fd4c).
// The stand-in must answer a Pi User-Agent with the catalog for its version, never a redirect to a pi-version URL.
func TestModelCatalogProtocolServesPiUserAgentsTheirVersion(t *testing.T) {
	version := "0.84.4"
	typed := parseModelCatalogRequest(mustParseURL(t, "https://pi.dev/api/models/providers/openrouter?types=chat%2Cimage"), "pi/0.84.4 (linux; node/v22.0.0; x64)")
	if typed.kind != "catalog" || typed.piVersion == nil || *typed.piVersion != version || typed.representation != "typed" {
		t.Fatalf("typed request = %+v, want catalog for %s, typed", typed, version)
	}
	legacy := parseModelCatalogRequest(mustParseURL(t, "https://pi.dev/api/models"), "pi/0.84.4")
	if legacy.kind != "catalog" || legacy.piVersion == nil || *legacy.piVersion != version || legacy.representation != "legacy" {
		t.Fatalf("legacy request = %+v, want catalog for %s, legacy", legacy, version)
	}
	// An explicit pi-version wins over the User-Agent version.
	explicit := parseModelCatalogRequest(mustParseURL(t, "https://pi.dev/api/models?pi-version=0.83.0"), "pi/0.85.1 (linux; node/v22.0.0; x64)")
	if explicit.kind != "catalog" || explicit.piVersion == nil || *explicit.piVersion != "0.83.0" || explicit.representation != "legacy" {
		t.Fatalf("explicit request = %+v, want catalog for 0.83.0, legacy", explicit)
	}
}

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}
