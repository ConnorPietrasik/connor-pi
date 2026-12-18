package cli

import (
	"os"
	"strings"
	"testing"
)

// print-mode.ts:97-99 and rpc-mode.ts:341-343 bind the command context's reload to session.reload() (agent-session.ts:3575-3625 in 0.99.2), so
// `await ctx.reload()` works in every mode. These tests run the real binary in print, JSON and RPC mode with a Node, Go, Python, Rust and Lisp extension whose command
// rewrites the settings, a context file, a prompt template and a skill, then reloads. The extension's log shows the order Pi produces: the old instance gets session_shutdown
// (reason "reload"), every factory runs again, and the new instance's session_start (reason "reload") reads the reloaded settings, system prompt,
// active tools and command catalog.

const reloadProbeNode = `import { appendFileSync, mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
export default function (pi) {
  const log = (line) => appendFileSync(process.env.RELOAD_PROBE_LOG, line + "\n");
  log("factory");
  pi.on("session_start", async (event, ctx) => {
    const commands = pi.getCommands().map((command) => command.name).filter((name) => name.includes("reloaded")).sort();
    log("start:" + event.reason + " quiet=" + pi.getSettings().quietStartup + " marker=" + ctx.getSystemPrompt().includes("RELOAD_MARKER_CONTEXT") + " tools=" + pi.getActiveTools().join(",") + " commands=" + commands.join(","));
  });
  pi.on("session_shutdown", async (event) => log("shutdown:" + event.reason + (event.reason === "reload" ? " tools=" + pi.getActiveTools().join(",") : "")));
  pi.registerCommand("reloadme", {
    description: "Rewrite settings and a context file, then reload",
    handler: async (_args, ctx) => {
      writeFileSync(join(process.env.PIG_CODING_AGENT_DIR, "settings.json"), JSON.stringify({ quietStartup: false, defaultTools: ["+grep"] }));
      writeFileSync(join(ctx.cwd, "AGENTS.md"), "RELOAD_MARKER_CONTEXT");
      mkdirSync(join(process.env.PIG_CODING_AGENT_DIR, "prompts"), { recursive: true });
      writeFileSync(join(process.env.PIG_CODING_AGENT_DIR, "prompts", "reloaded.md"), "---\ndescription: Added by the reload\n---\nreloaded template");
      mkdirSync(join(process.env.PIG_CODING_AGENT_DIR, "skills", "reloaded-skill"), { recursive: true });
      writeFileSync(join(process.env.PIG_CODING_AGENT_DIR, "skills", "reloaded-skill", "SKILL.md"), "---\nname: reloaded-skill\ndescription: Added by the reload\n---\nSkill body");
      await ctx.reload();
      log("returned");
    },
  });
}
`

const reloadProbeGo = `package reloadprobe

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	sdk "github.com/Pi-in-Go/PiG/extensions/sdk"
)

func logLine(line string) {
	file, err := os.OpenFile(os.Getenv("RELOAD_PROBE_LOG"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = file.Close() }()
	_, _ = file.WriteString(line + "\n")
}

func Extension() *sdk.Extension {
	logLine("factory")
	e := sdk.New("reloadprobe")
	e.OnSessionStart(func(ctx sdk.Context, event map[string]any) (any, error) {
		settings, _ := ctx.GetSettings()
		prompt, _ := ctx.GetSystemPrompt()
		tools, _ := ctx.GetActiveTools()
		var commands []string
		if infos, err := ctx.GetCommands(); err == nil {
			for _, info := range infos {
				if strings.Contains(info.Name, "reloaded") {
					commands = append(commands, info.Name)
				}
			}
		}
		sort.Strings(commands)
		logLine(fmt.Sprintf("start:%v quiet=%v marker=%v tools=%s commands=%s", event["reason"], settings["quietStartup"], strings.Contains(prompt, "RELOAD_MARKER_CONTEXT"), strings.Join(tools, ","), strings.Join(commands, ",")))
		return nil, nil
	})
	e.OnSessionShutdown(func(ctx sdk.Context, event map[string]any) (any, error) {
		line := fmt.Sprintf("shutdown:%v", event["reason"])
		if event["reason"] == "reload" {
			tools, err := ctx.GetActiveTools()
			if err != nil {
				return nil, err
			}
			line += " tools=" + strings.Join(tools, ",")
		}
		logLine(line)
		return nil, nil
	})
	e.Command("reloadme", "Rewrite settings and a context file, then reload", func(ctx sdk.Context, args string) error {
		if err := os.WriteFile(filepath.Join(os.Getenv("PIG_CODING_AGENT_DIR"), "settings.json"), []byte("{\"quietStartup\":false,\"defaultTools\":[\"+grep\"]}"), 0o600); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(ctx.Cwd(), "AGENTS.md"), []byte("RELOAD_MARKER_CONTEXT"), 0o600); err != nil {
			return err
		}
		agentDir := os.Getenv("PIG_CODING_AGENT_DIR")
		for path, content := range map[string]string{
			filepath.Join(agentDir, "prompts", "reloaded.md"):                      "---\ndescription: Added by the reload\n---\nreloaded template",
			filepath.Join(agentDir, "skills", "reloaded-skill", "SKILL.md"): "---\nname: reloaded-skill\ndescription: Added by the reload\n---\nSkill body",
		} {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				return err
			}
		}
		if err := ctx.Reload(); err != nil {
			return err
		}
		logLine("returned")
		return nil
	})
	return e
}
`

// wantReloadLog is the extension's log for one /reloadme and the quit that ends the run. grep joins the active tools because the settings the command wrote add it to defaultTools (agent-session.ts:3598-3609).
// The session_shutdown handler of the reload reads the active tools through its ctx: Pi invalidates the old runner only once those handlers have returned (agent-session.ts:3825-3826 `await emitSessionShutdownEvent(oldRunner, ...); oldRunner.invalidate();`), so a call a handler of it makes is served. Both callers of the host's reload emit the event and await it first: coding.Session.Reload for print, JSON and RPC mode, the interactive /reload for the TUI.
var wantReloadLog = []string{
	"factory",
	"start:startup quiet=true marker=false tools=read,bash,edit,write commands=",
	"shutdown:reload tools=read,bash,edit,write",
	"factory",
	"start:reload quiet=false marker=true tools=read,bash,edit,write,grep commands=reloaded,skill:reloaded-skill",
	"returned",
	"shutdown:quit",
}

func readReloadLog(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the extension logged nothing: %v", err)
	}
	return strings.Split(strings.TrimRight(string(data), "\n"), "\n")
}

func mustReadFile(path string) []byte {
	data, _ := os.ReadFile(path)
	return data
}

const reloadFailureProbeNode = `import { appendFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
export default function (pi) {
  const log = (line) => appendFileSync(process.env.RELOAD_PROBE_LOG, line + "\n");
  pi.on("session_shutdown", async (event) => log("shutdown:" + event.reason));
  pi.registerCommand("reloadfail", {
    description: "Reload with a settings file Pi's resource loader rejects",
    handler: async (_args, ctx) => {
      writeFileSync(join(process.env.PIG_CODING_AGENT_DIR, "settings.json"), JSON.stringify({ prompts: ["file:///a%2Fb"] }));
      try {
        await ctx.reload();
        log("resolved");
      } catch (error) {
        log("rejected:" + error.message);
      }
    },
  });
}
`

const reloadStaleProbeNode = `import { appendFileSync } from "node:fs";
export default function (pi) {
  const log = (line) => appendFileSync(process.env.RELOAD_PROBE_LOG, line + "\n");
  pi.registerCommand("reloadstale", {
    description: "Use the captured pi after the reload",
    handler: async (_args, ctx) => {
      await ctx.reload();
      log("returned");
      try {
        pi.getActiveTools();
        log("live");
      } catch (error) {
        log("stale:" + error.message);
      }
    },
  });
}
`

const reloadFailureStaleProbeNode = `import { appendFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
export default function (pi) {
  const log = (line) => appendFileSync(process.env.RELOAD_PROBE_LOG, line + "\n");
  pi.on("session_shutdown", async (event) => log("shutdown:" + event.reason));
  pi.registerCommand("reloadfail", {
    description: "Reload with a settings file Pi's resource loader rejects, then use the captured pi",
    handler: async (_args, ctx) => {
      writeFileSync(join(process.env.PIG_CODING_AGENT_DIR, "settings.json"), JSON.stringify({ prompts: ["file:///a%2Fb"] }));
      try {
        await ctx.reload();
        log("resolved");
      } catch (error) {
        log("rejected:" + error.message);
      }
      try {
        pi.getActiveTools();
        log("live");
      } catch (error) {
        log("stale:" + error.message);
      }
    },
  });
}
`

const reloadBusyProbeNode = `import { appendFileSync, existsSync, writeFileSync } from "node:fs";
import { join } from "node:path";
const dir = process.env.RELOAD_BUSY_DIR;
const log = (line) => appendFileSync(join(dir, "log"), line + "\n");
const until = async (name) => { while (!existsSync(join(dir, name))) await new Promise((resolve) => setTimeout(resolve, 20)); };
export default function (pi) {
  pi.on("session_shutdown", async (event) => log("shutdown:" + event.reason));
  pi.registerTool({
    name: "wait_then_succeed", label: "Wait then succeed", description: "Use the tool context after waiting",
    parameters: { type: "object", properties: {} },
    async execute(_id, _params, _signal, _update, ctx) {
      writeFileSync(join(dir, "started"), "");
      await until("release");
      try {
        ctx.getSystemPrompt();
        log("tool:ctx live");
      } catch (error) {
        log("tool:ctx threw:" + error.message);
      }
      writeFileSync(join(dir, "done"), "");
      return { content: [{ type: "text", text: "tool succeeded" }], details: {} };
    },
  });
  pi.registerCommand("reloadbusy", {
    description: "Start the tool, then reload while it runs",
    handler: async (_args, ctx) => {
      pi.sendUserMessage("Run: ext tool wait_then_succeed");
      await until("started");
      try {
        await ctx.reload();
        log("resolved");
      } catch (error) {
        log("rejected:" + error.message);
      }
      try {
        pi.getActiveTools();
        log("command pi live");
      } catch (error) {
        log("command pi threw:" + error.message);
      }
      writeFileSync(join(dir, "release"), "");
      await until("done");
    },
  });
}
`
