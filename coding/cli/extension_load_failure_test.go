package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testenv"
)

type startupRun struct {
	err    error
	stdout string
	stderr string
}

func runPigStartup(t *testing.T, binary, home, agentDir, cwd, stdin string, args ...string) startupRun {
	t.Helper()
	testenv.RequireSubprocess(t, "pig-cli")
	cmd := exec.Command(binary, append([]string{"--model", "test-faux/faux-1", "--offline"}, args...)...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), "HOME="+home, "PIG_HOME="+filepath.Join(home, "pig"), "PIG_CODING_AGENT_DIR="+agentDir, "PIG_TEST_FAUX=1")
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return startupRun{err: err, stdout: stdout.String(), stderr: stderr.String()}
}
