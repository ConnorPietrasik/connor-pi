package ai_test

import (
	"reflect"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding"
)

// .upstream/v0.87.1/packages/ai/test/providers.test.ts:734
func TestFauxQueuedResponsesThroughModelRuntime(t *testing.T) {
	services, err := coding.CreateAgentSessionServices(coding.CreateAgentSessionServicesOptions{CWD: t.TempDir(), AgentDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	provider := ai.NewFauxProvider(ai.FauxConfig{})
	provider.SetResponses([]ai.FauxResponseStep{ai.FauxStaticStep(ai.FauxResponse{Content: []ai.FauxContentBlock{ai.FauxText("hello from faux")}, StopReason: "stop"})})
	result := services.ModelRuntime().CompleteSimple(t.Context(), provider.GetModel(), ai.Context{Messages: []ai.Message{ai.UserMessage{Content: ai.UserText("hi")}}}, ai.StreamOptions{})
	if result.StopReason != ai.StopReasonStop || !reflect.DeepEqual(result.Content, []ai.AssistantContentBlock{ai.TextContent{Text: "hello from faux"}}) || provider.CallCount() != 1 {
		t.Fatalf("result=%#v calls=%d", result, provider.CallCount())
	}
}
