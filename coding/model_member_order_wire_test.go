package coding

// pi: packages/coding-agent/src/core/provider-composer.ts (mergeCompat 124-146, model overrides 199-208, modelFromJson 246-249,
// extensionModelFromDefinition 299), packages/coding-agent/src/core/model-config.ts (185, 193: JSON.parse and a check, no copy) and
// packages/ai/src/api/openai-completions.ts (897-910 chat-template values, 979-980 provider, 994-997 sampling parameters).

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/orderedjson"
)

// memberOrderRequest is the body of the one request a model of services sends for a prompt, as an ordered object.
func memberOrderRequest(t *testing.T, server *httptest.Server, bodies <-chan []byte, services *AgentSessionServices, spec string, options ai.StreamOptions) *orderedjson.Object {
	t.Helper()
	model, err := BuildModel(spec, services)
	if err != nil {
		t.Fatal(err)
	}
	message := services.ModelRuntime().CompleteSimple(t.Context(), model, ai.Context{Messages: []ai.Message{ai.UserMessage{Content: ai.UserText("hello")}}}, options)
	if message.StopReason != ai.StopReasonError {
		t.Fatalf("fixture error response = %+v", message)
	}
	select {
	case body := <-bodies:
		object, err := orderedjson.Parse(body)
		if err != nil {
			t.Fatalf("request body %s: %v", body, err)
		}
		return object
	default:
		t.Fatalf("no request reached %s: %+v", server.URL, message)
		return nil
	}
}

// memberOrderServer answers every request with an error after handing its body on.
func memberOrderServer(t *testing.T) (*httptest.Server, <-chan []byte) {
	t.Helper()
	bodies := make(chan []byte, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		bodies <- body
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"fixture request captured"}}`))
	}))
	t.Cleanup(server.Close)
	return server, bodies
}

// modelsJSONServices is the services of an agent directory whose models.json is text, byte for byte.
func modelsJSONServices(t *testing.T, text string) *AgentSessionServices {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "models.json"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	services, err := CreateAgentSessionServices(CreateAgentSessionServicesOptions{CWD: dir, AgentDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(services.Close)
	if message := services.Registry().GetError(); message != "" {
		t.Fatal(message)
	}
	return services
}

// samplingMembers is the request's members that are among names, in the request's order.
func samplingMembers(request *orderedjson.Object, names ...string) []string {
	var members []string
	for _, key := range request.Keys() {
		if slices.Contains(names, key) {
			members = append(members, key)
		}
	}
	return members
}

func requireMember(t *testing.T, request *orderedjson.Object, member, want string) {
	t.Helper()
	if got, _ := request.Get(member); string(got) != want {
		t.Errorf("%s is sent as\n  %s\nPi sends\n  %s", member, got, want)
	}
}
