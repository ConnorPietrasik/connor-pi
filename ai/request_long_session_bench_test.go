package ai

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// longSessionHistory is the context the long-session row (Pi-Bolt bench/long_session.py) sends at its last prompt: prompts
// prompts, each a user message, four turns that stream about 120 words and read a 48 KB source file, and a closing answer.
func longSessionHistory(prompts int) []Message {
	words := strings.Repeat("lorem ipsum dolor sit amet consectetur adipiscing elit ", 15)
	line := "\tconst value = this.session.get(\"key\") ?? `fallback ${index}`; // <tag> & \\path\n"
	file := strings.Repeat(line, 48<<10/len(line))
	messages := make([]Message, 0, prompts*10)
	for prompt := range prompts {
		messages = append(messages, UserMessage{Content: UserText("Read the four fixture files")})
		for turn := range 4 {
			id := fmt.Sprintf("call_%d", turn)
			call := ToolCall{ID: id, Name: "read"}
			call.SetStreamingArguments(fmt.Sprintf(`{"path": "fixture/file-%d.ts"}`, turn))
			messages = append(messages,
				AssistantMessage{API: APIOpenAICompletions, Provider: "fake", Model: "fake-model", StopReason: StopReasonToolUse, Content: []AssistantContentBlock{TextContent{Text: words}, call}},
				ToolResultMessage{ToolCallID: id, ToolName: "read", Content: []ToolResultMessageContent{TextContent{Text: file + fmt.Sprint(prompt, turn)}}},
			)
		}
		messages = append(messages, AssistantMessage{API: APIOpenAICompletions, Provider: "fake", Model: "fake-model", StopReason: StopReasonStop, Content: []AssistantContentBlock{TextContent{Text: words + fmt.Sprintf("\n\nDone: read all four files (prompt %d).", prompt+1)}}})
	}
	return append(messages, UserMessage{Content: UserText("Read the four fixture files")})
}

// BenchmarkCompletionsRequestLongSession converts and encodes the completions request of the long-session row's 75th prompt
// (about 750 messages and 14 MB), the per-request work that grows with the history.
func BenchmarkCompletionsRequestLongSession(b *testing.B) {
	transcript := NormalizeContext(Context{SystemPrompt: "You are a coding agent.", Messages: longSessionHistory(75), Frozen: true})
	provider := NewOpenAIProvider(OpenAIConfig{ProviderID: "fake", Model: "fake-model", BaseURL: "http://127.0.0.1:1/v1", APIKey: "fake"}).(*openAIProvider)
	build := func() int {
		conversion, err := provider.convertTranscript(transcript, nil, false)
		if err != nil {
			b.Fatal(err)
		}
		body, err := marshalSpliced(oaiRequest{Model: "fake-model", Messages: conversion.chat, Stream: true}, requestStrings, marshalRequestBody)
		if err != nil {
			b.Fatal(err)
		}
		return body.size
	}
	b.ReportMetric(float64(build()), "request-bytes")
	b.ReportAllocs()
	for b.Loop() {
		build()
	}
}

// largeWriteHistory is the large-write row's follow-up request: a write call carrying a 200 KB file, its result and the next prompt.
func largeWriteHistory() []Message {
	content := strings.Repeat("\tconst value = \"<tag>\" & `x`;\n", 200<<10/31)
	call := ToolCall{ID: "call_1", Name: "write"}
	call.SetStreamingArguments(`{"path":"big.ts","content":` + strconv.Quote(content) + `}`)
	// The agent encodes the arguments once when the call ends (agent.newPendingToolCall).
	if _, err := call.ArgumentsJSON(); err != nil {
		panic(err)
	}
	return []Message{
		UserMessage{Content: UserText("Write big.ts")},
		AssistantMessage{API: APIOpenAICompletions, Provider: "fake", Model: "fake-model", StopReason: StopReasonToolUse, Content: []AssistantContentBlock{call}},
		ToolResultMessage{ToolCallID: "call_1", ToolName: "write", Content: []ToolResultMessageContent{TextContent{Text: "Successfully wrote 204800 bytes to big.ts"}}},
		UserMessage{Content: UserText("next")},
	}
}

// BenchmarkRequestLargeWriteFollowUp converts and encodes the request after a 200 KB write call, on completions and Responses. Each case builds the request once before the timed loop. The first build of a process makes what every later request reuses: the JSON encoders of the request types, the index of the generated models, the splice plan of the payload type and the request string cache's entry of the 200 KB arguments. Another benchmark of the package makes some of these when it runs first, so a loop that held the first build would count one number alone and another after the rest of the package.
func BenchmarkRequestLargeWriteFollowUp(b *testing.B) {
	messages := largeWriteHistory()
	b.Run("completions", func(b *testing.B) {
		transcript := NormalizeContext(Context{Messages: messages, Frozen: true})
		provider := NewOpenAIProvider(OpenAIConfig{ProviderID: "fake", Model: "fake-model", BaseURL: "http://127.0.0.1:1/v1", APIKey: "fake"}).(*openAIProvider)
		build := func() {
			conversion, err := provider.convertTranscript(transcript, nil, false)
			if err != nil {
				b.Fatal(err)
			}
			if _, err := marshalSpliced(oaiRequest{Model: "fake-model", Messages: conversion.chat, Stream: true}, requestStrings, marshalRequestBody); err != nil {
				b.Fatal(err)
			}
		}
		build()
		b.ReportAllocs()
		for b.Loop() {
			build()
		}
	})
	b.Run("responses", func(b *testing.B) {
		provider := &openAIResponsesProvider{}
		build := func() {
			items, err := provider.convertMessages(messages, nil)
			if err != nil {
				b.Fatal(err)
			}
			if _, err := marshalSpliced(items, requestStrings, marshalRequestBody); err != nil {
				b.Fatal(err)
			}
		}
		build()
		b.ReportAllocs()
		for b.Loop() {
			build()
		}
	})
}
