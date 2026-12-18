package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

// promptResponses returns the `prompt` responses for id, as upstream's getPromptResponses (rpc-prompt-response-semantics.test.ts:84-88).
func promptResponses(records []rpcRecord, id string) []rpcRecord {
	var responses []rpcRecord
	for _, r := range records {
		if r["id"] == id && r["type"] == "response" && r["command"] == "prompt" {
			responses = append(responses, r)
		}
	}
	return responses
}

func assertPromptFailure(t *testing.T, records []rpcRecord, id string) rpcRecord {
	t.Helper()
	responses := promptResponses(records, id)
	if len(responses) != 1 || responses[0]["success"] != false {
		t.Fatalf("prompt %s responses=%#v", id, responses)
	}
	return responses[0]
}

// assertPromptDisposition asserts one successful prompt response whose data is exactly {disposition}, the shape rpc-mode.ts:403-407 writes.
func assertPromptDisposition(t *testing.T, records []rpcRecord, id, disposition string) {
	t.Helper()
	responses := promptResponses(records, id)
	want := rpcRecord{"id": id, "type": "response", "command": "prompt", "success": true, "data": map[string]any{"disposition": disposition}}
	if len(responses) != 1 || !reflect.DeepEqual(responses[0], want) {
		t.Fatalf("prompt %s responses=%#v want one %#v", id, responses, want)
	}
}

// rpcExtension writes an extension the RPC process loads with -e, the analogue of createTestExtensionsResult([factory]) (rpc-prompt-response-semantics.test.ts:99-104,149).
func rpcExtension(t *testing.T, source string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "extension.mjs")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// awaitRecord waits until want has been read from the RPC output, whether it arrived before the call or after it, and fails on the first response to id that is not want.
func (f *upstreamRPC) awaitRecord(want rpcRecord) {
	f.p.t.Helper()
	if slices.ContainsFunc(f.seen, func(r rpcRecord) bool { return reflect.DeepEqual(r, want) }) {
		return
	}
	f.await(fmt.Sprintf("%v", want), func(r rpcRecord) bool { return reflect.DeepEqual(r, want) })
}

// awaitDisposition reads the response to a steer or follow_up and asserts its data is exactly {disposition}, the shape rpc-mode.ts:419-425 writes.
func (f *upstreamRPC) awaitDisposition(id, command, disposition string) {
	f.p.t.Helper()
	want := rpcRecord{"id": id, "type": "response", "command": command, "success": true, "data": map[string]any{"disposition": disposition}}
	if got := f.response(id); !reflect.DeepEqual(got, want) {
		f.p.t.Fatalf("response to %s = %#v, want %#v", id, got, want)
	}
}
