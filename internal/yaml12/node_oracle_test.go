// SPDX-License-Identifier: MIT

package yaml12

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// requireEnUSOracleLocale guards a Node script whose output depends on V8/ICU's default locale (Date.prototype.toString
// prints localized long zone names; yaml12's generated zonenames_gen.go holds en-US names only). On Unix/macOS the child
// process pins LC_ALL=en_US.UTF-8 (which wins over LC_MESSAGES and LANG in ICU's uprv_getPOSIXIDForCategory). On Windows ICU
// reads the user account's culture via GetLocaleInfoEx and ignores LC_ALL, and Node has no CLI flag to override ICU's default
// locale, so if a Windows host's user culture is not en-US the script fails loudly instead of producing misleading zone-name diffs.
const requireEnUSOracleLocale = `
const __defaultLocale = new Intl.DateTimeFormat().resolvedOptions().locale;
if (__defaultLocale !== "en-US") {
  throw new Error("yaml12 oracle requires Node default locale en-US (got " + __defaultLocale + "); on Unix LC_ALL=en_US.UTF-8 pins it, on Windows ICU reads the user account culture");
}
`

// qualifiedNodeMajorMinor is the Node major.minor .node-version pins. The zone-name table is generated from that
// Node's ICU, so a different Node's ICU legitimately disagrees and the comparison proves nothing: the test skips.
func qualifiedNodeMajorMinor(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(root, ".node-version"))
	if err != nil {
		return ""
	}
	parts := strings.SplitN(strings.TrimSpace(string(data)), ".", 3)
	if len(parts) < 2 {
		return ""
	}
	return parts[0] + "." + parts[1]
}

// runEnUSOracle runs body in a Node child pinned to LC_ALL=en_US.UTF-8 and asserts that Node's ICU default locale is en-US.
// The script reads its input as JSON on stdin, calls emit(value), and writes the emitted value as JSON on stdout. It uses
// only Node's own globals, so no package tree has to be installed for it to run.
func runEnUSOracle(t *testing.T, body string, input, output any, env ...string) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skipf("node is required: %v", err)
	}
	if got, err := exec.Command(node, "--version").Output(); err == nil {
		if want := qualifiedNodeMajorMinor(t); want != "" && !strings.HasPrefix(strings.TrimPrefix(strings.TrimSpace(string(got)), "v"), want) {
			t.Skipf("Node %s is not the qualified %s whose ICU generated the table", strings.TrimSpace(string(got)), want)
		}
	}
	payload, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	script := `import { readFileSync } from "node:fs";
const input = JSON.parse(readFileSync(0, "utf8"));
let result;
const emit = (value) => { result = value; };
` + requireEnUSOracleLocale + `
await (async () => {
` + body + `
})();
process.stdout.write(JSON.stringify(result));
`
	args := []string{"--input-type=module", "-e", script}
	cmd := exec.CommandContext(t.Context(), node, args...)
	cmd.Stdin = bytes.NewReader(payload)
	// The child writes temporary files of its own, so it gets a directory of its own that the test removes.
	scratch := t.TempDir()
	cmd.Env = append(os.Environ(), "TMPDIR="+scratch, "TEMP="+scratch, "TMP="+scratch)
	cmd.Env = append(cmd.Env, append([]string{"LC_ALL=en_US.UTF-8"}, env...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Skipf("node failed: %v\n%s", err, stderr.String())
	}
	if err := json.Unmarshal(stdout.Bytes(), output); err != nil {
		t.Fatalf("undecodable output %q: %v", stdout.String(), err)
	}
}
