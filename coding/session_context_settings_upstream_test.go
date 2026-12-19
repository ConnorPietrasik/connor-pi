// SPDX-License-Identifier: MIT

package coding

import (
	"fmt"
	"testing"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	icodingagent "github.com/Pi-in-Go/PiG/internal/codingagent"
)

func TestRestoreSessionRuntimeStateDoesNotProjectMessages(t *testing.T) {
	services := newTestServices(t)
	session := icodingagent.NewSession("settings-only", services.CWD())
	for i := range 1000 {
		if _, err := session.AppendMessage(agent.AgentMessage{User: &agent.UserMessage{Role: "user", Content: ai.UserContentBlocks{ai.TextContent{Text: fmt.Sprintf("message %d", i)}}}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := session.AppendMessage(agent.AgentMessage{Assistant: &agent.AssistantMessage{Role: "assistant", Content: []ai.AssistantContentBlock{ai.TextContent{Text: "last"}}, StopReason: ai.StopReasonStop}}); err != nil {
		t.Fatal(err)
	}
	if _, err := session.AppendThinkingLevelChange("high"); err != nil {
		t.Fatal(err)
	}
	projection := testing.AllocsPerRun(10, func() { _ = icodingagent.BuildSessionProjection(session.GetBranch(), icodingagent.LastLeaf(), nil) })
	restored := testing.AllocsPerRun(10, func() { restoreSessionRuntimeState(session, services, nil, ai.ThinkingLow, true) })
	if restored >= projection {
		t.Fatalf("settings restoration allocates %.0f, full message projection %.0f", restored, projection)
	}
}
