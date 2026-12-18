package cli

import (
	"os"
	"strings"
	"testing"
)

func TestHelpTextMentionsPiglets(t *testing.T) {
	help := captureStdout(func() { printHelp(os.Stdout, false) })
	for _, want := range []string{"--piglet <name|path>", "pig piglet <command>"} {
		if !strings.Contains(help, want) {
			t.Fatalf("help text missing %q:\n%s", want, help)
		}
	}
	for _, removed := range []string{"  --piglets", "  pig piglets"} {
		if strings.Contains(help, removed) {
			t.Fatalf("help text contains removed piglet syntax %q:\n%s", removed, help)
		}
	}
}

// Pi main c23b9ec1 args.ts: the auth line reads "Log in or out, print credentials, or check provider readiness" now that auth login and logout exist.
func TestHelpTextDescribesAuthLoginLogoutAndStatus(t *testing.T) {
	help := captureStdout(func() { printHelp(os.Stdout, false) })
	if want := "pig auth <command>            Log in or out, print credentials, or check provider readiness"; !strings.Contains(help, want) {
		t.Fatalf("help lacks the auth line %q:\n%s", want, help)
	}
}

func TestHelpTextMentionsProviderEnvVars(t *testing.T) {
	help := captureStdout(func() { printHelp(os.Stdout, false) })
	for _, envVar := range []string{
		"TOGETHER_API_KEY",
		// Pi 1397070024: a variable per Qwen Token Plan.
		"QWEN_TOKEN_PLAN_TEAM_API_KEY",
		"QWEN_TOKEN_PLAN_TEAM_CN_API_KEY",
		"QWEN_TOKEN_PLAN_INDIVIDUAL_API_KEY",
		"QWEN_TOKEN_PLAN_INDIVIDUAL_CN_API_KEY",
		"XIAOMI_API_KEY",
		"XIAOMI_TOKEN_PLAN_CN_API_KEY",
		"XIAOMI_TOKEN_PLAN_AMS_API_KEY",
		"XIAOMI_TOKEN_PLAN_SGP_API_KEY",
	} {
		if !strings.Contains(help, envVar) {
			t.Fatalf("help text missing %s env var:\n%s", envVar, help)
		}
	}
}

func captureStdout(fn func()) string {
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		panic(err)
	}
	os.Stdout = w
	defer func() { os.Stdout = old }()
	readDone := drainPipe(r)
	fn()
	_ = w.Close()
	result := <-readDone
	_ = r.Close()
	if result.err != nil {
		panic(result.err)
	}
	return string(result.data)
}

// PiG's /share returns the gateway's canonical URL (D64), so Pi's
// PI_SHARE_VIEWER_URL has no effect and --help must not advertise it or its
// pi.dev default.
func TestHelpOmitsUnusedShareViewerURL(t *testing.T) {
	var out strings.Builder
	printHelp(&out, false)
	if strings.Contains(out.String(), "PI_SHARE_VIEWER_URL") || strings.Contains(out.String(), "pi.dev") {
		t.Fatalf("help advertises the unused share viewer URL:\n%s", out.String())
	}
}
