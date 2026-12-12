// SPDX-FileCopyrightText: Copyright (c) 2025 Mario Zechner
// SPDX-License-Identifier: MIT

package compaction

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

type upstreamCompactionBuilder struct {
	t       *testing.T
	entries []codingagent.SessionEntry
}

func (b *upstreamCompactionBuilder) add(kind string, fields map[string]any) codingagent.SessionEntry {
	b.t.Helper()
	id := fmt.Sprintf("test-id-%d", len(b.entries))
	var parent *string
	if len(b.entries) > 0 {
		parent = new(b.entries[len(b.entries)-1].Base().ID)
	}
	fields["type"] = kind
	fields["id"] = id
	fields["parentId"] = parent
	fields["timestamp"] = time.Now().UTC().Format(time.RFC3339Nano)
	entry := mustSessionEntry(b.t, fields)
	b.entries = append(b.entries, entry)
	return entry
}
func piUsage(input, output, read, write int) *ai.Usage {
	return &ai.Usage{Input: input, Output: output, CacheRead: read, CacheWrite: write, TotalTokens: input + output + read + write}
}
func piUser(text string) agent.AgentMessage {
	return agent.AgentMessage{User: &agent.UserMessage{Role: "user", Content: ai.UserContentBlocks{ai.TextContent{Text: text}}, Timestamp: time.Now().UnixMilli()}}
}
func piAssistant(text string, usage *ai.Usage) agent.AgentMessage {
	if usage == nil {
		usage = piUsage(100, 50, 0, 0)
	}
	return agent.AgentMessage{Assistant: &agent.AssistantMessage{Role: "assistant", Content: []ai.AssistantContentBlock{ai.TextContent{Text: text}}, API: "anthropic-messages", Provider: "anthropic", ModelID: "claude-sonnet-4-5", Usage: usage, StopReason: ai.StopReasonStop, Timestamp: time.Now().UnixMilli()}}
}
func (b *upstreamCompactionBuilder) message(m agent.AgentMessage) codingagent.SessionEntry {
	return b.add("message", map[string]any{"message": m})
}
func (b *upstreamCompactionBuilder) user(text string) codingagent.SessionEntry {
	return b.message(piUser(text))
}
func (b *upstreamCompactionBuilder) assistant(text string, usage *ai.Usage) codingagent.SessionEntry {
	return b.message(piAssistant(text, usage))
}
func (b *upstreamCompactionBuilder) compact(summary, kept string) codingagent.SessionEntry {
	return b.add("compaction", map[string]any{"summary": summary, "firstKeptEntryId": kept, "tokensBefore": 10000})
}
func largeUpstreamSession(t *testing.T) []codingagent.SessionEntry {
	t.Helper()
	data, err := os.ReadFile("../../../.upstream/current/packages/coding-agent/test/fixtures/large-session.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "large.jsonl")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := codingagent.NewSessionManagerWithDir(t.TempDir(), t.TempDir()).Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return s.GetEntries()
}
