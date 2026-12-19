package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
	"github.com/Pi-in-Go/PiG/internal/testenv"
)

// piCatalogModelJSON is JSON.stringify of every chat model in Pi's MODELS, keyed by "provider/id": the bytes Pi's RPC
// model objects of built-in models carry.
func piCatalogModelJSON(t *testing.T) map[string]string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "extensions", "sdk-ts", "node_modules", "@earendil-works", "pi-coding-agent"))
	if err != nil {
		t.Fatal(err)
	}
	const script = `
const [root] = process.argv.slice(1);
const url = require('node:url').pathToFileURL(require('node:path').join(root, 'node_modules/@earendil-works/pi-ai/dist/models.generated.js')).href;
import(url).then(({ MODELS }) => {
  const out = {};
  for (const [provider, models] of Object.entries(MODELS)) {
    for (const model of Object.values(models)) out[provider + "/" + model.id] = JSON.stringify(model);
  }
  process.stdout.write(JSON.stringify(out));
});`
	cmd := exec.CommandContext(t.Context(), "node", "-e", script, root)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	raw, err := cmd.Output()
	if err != nil {
		t.Fatalf("Pi oracle: %v\n%s", err, stderr.String())
	}
	var models map[string]string
	if err := json.Unmarshal(raw, &models); err != nil {
		t.Fatal(err)
	}
	return models
}

// runRPCRounds runs pig in RPC mode and sends each round of commands once every command of the previous round has its
// response. It returns the data of each response by command id and fails the test on a failed response.
func runRPCRounds(t *testing.T, bin, agentDir string, args []string, rounds [][]string) map[string]json.RawMessage {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testbudget.Wait(t))
	defer cancel()
	cmd := modePigCommand(ctx, t, bin, agentDir, args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	child, err := testenv.Start(t, cmd)
	if err != nil {
		t.Fatal(err)
	}
	responses := map[string]json.RawMessage{}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 1<<20), 64<<20)
	for _, round := range rounds {
		pending := map[string]bool{}
		for _, command := range round {
			var head struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal([]byte(command), &head); err != nil || head.ID == "" {
				t.Fatalf("command without an id: %s", command)
			}
			pending[head.ID] = true
			if _, err := io.WriteString(stdin, command+"\n"); err != nil {
				t.Fatalf("write %s: %v\nstderr: %s", head.ID, err, stderr.String())
			}
		}
		for len(pending) > 0 && scanner.Scan() {
			var response struct {
				ID      string          `json:"id"`
				Type    string          `json:"type"`
				Success bool            `json:"success"`
				Data    json.RawMessage `json:"data"`
			}
			if err := json.Unmarshal(scanner.Bytes(), &response); err != nil || response.Type != "response" || response.ID == "" {
				continue
			}
			if !response.Success {
				t.Fatalf("%s failed: %s", response.ID, scanner.Text())
			}
			responses[response.ID] = response.Data
			delete(pending, response.ID)
		}
		if len(pending) > 0 {
			t.Fatalf("no response to %v (%v)\nstderr: %s", slices.Sorted(maps.Keys(pending)), scanner.Err(), stderr.String())
		}
	}
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, stdout)
	if err := child.Wait(); err != nil {
		t.Fatalf("pig --mode rpc: %v\nstderr: %s", err, stderr.String())
	}
	return responses
}
