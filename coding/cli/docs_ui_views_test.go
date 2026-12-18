package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The tests below run what the documentation page ui-views.md teaches (D614). They take the page's
// complete extensions and its Piglet out of the page's code fences, load them in the real binary over rpc, attach
// as a client with the terminal's claims and as one with the web page's, and raise the intents the page declares.
// An example that the page breaks fails here.

// The page is the shipped bundle's: internal/pigdocs/content.
const docsUIViewsPagePath = "../../internal/pigdocs/content/ui-views.md"

var docsUIViewsFence = regexp.MustCompile("(?ms)^```(js|yaml|go)\n(.*?)\n```$")

var docsUIViewsExampleName = regexp.MustCompile(`^// ([a-z-]+\.mjs|[a-z]+/extension\.go): `)

// docsUIViewsSamples returns the page, its complete extensions by file name and its Piglet.
func docsUIViewsSamples(t *testing.T) (page string, examples map[string]string, piglet string) {
	t.Helper()
	raw, err := os.ReadFile(docsUIViewsPagePath)
	if err != nil {
		t.Fatal(err)
	}
	page = string(raw)
	examples = map[string]string{}
	for _, m := range docsUIViewsFence.FindAllStringSubmatch(page, -1) {
		if name := docsUIViewsExampleName.FindStringSubmatch(m[2]); m[1] != "yaml" && name != nil {
			examples[name[1]] = m[2] + "\n"
		}
		if m[1] == "yaml" {
			piglet = m[2] + "\n"
		}
	}
	if examples["todo.mjs"] == "" || examples["todo/extension.go"] == "" || examples["week.mjs"] == "" || examples["meter.mjs"] == "" || piglet == "" {
		t.Fatalf("%s holds %d examples and the Piglet %q, want todo.mjs, todo/extension.go, week.mjs, meter.mjs and a Piglet", docsUIViewsPagePath, len(examples), piglet)
	}
	return page, examples, piglet
}

// startDocsUIViews starts `pig --mode rpc` with args and waits until the session answers.
func startDocsUIViews(t *testing.T, args ...string) *rpcLines {
	t.Helper()
	argv := append([]string{"--mode", "rpc", "--model", "test-faux/echo", "--no-session"}, args...)
	cmd := exec.Command(buildPigBinaryForSignalTest(t), argv...)
	cmd.Env = append(os.Environ(), listenEnv(t, listenTempDir(t))...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr := &lockedBuffer{}
	cmd.Stderr = stderr
	cmd.WaitDelay = 10 * time.Second
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	c := newRPCLines(t, stdin, stdout, stderr)
	c.request(`{"id":"state","type":"get_state"}`)
	return c
}

// docsUIViewsExtension writes source as name in a new directory and returns its path.
func docsUIViewsExtension(t *testing.T, name, source string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

const docsUIViewsNodes = `"container","box","vstack","hstack","text","truncated-text","markdown","lines","spacer","dynamic-border","select-list","settings-list","input","editor","mouse-region","scroll-view"`

// The claims and limits below are the terminal's (internal/codingagent/view_client.go) and the reference page's
// (examples/ui-view-web/client.js). docsUIViewsDrawingClient is the page's with the scene profile, which no client of
// this tree states.
const (
	docsUIViewsTerminal = `{"slots":["widget-above","widget-below","panel","dialog"],"nodes":[` + docsUIViewsNodes + `,"grid"],"markdown":true,"imageFormats":[],` +
		`"limits":{"nodes":512,"depth":16,"snapshotBytes":262144,"textBytes":65536,"mounts":16,"intentArgBytes":4096},"input":{"keyboard":true,"pointer":false,"text":true},` +
		`"claims":[{"name":"client.kind","value":"terminal"},{"name":"size.columns","value":80}],"slotClaims":[{"slot":"panel","claims":[{"name":"size.rows","value":12}]},{"slot":"dialog","claims":[{"name":"size.columns","value":62},{"name":"size.rows","value":17}]}]}`
	docsUIViewsWebHead = `{"slots":["notify","status","widget-above","widget-below","header","footer","dialog","overlay","panel","tool-card","message","entry"],"nodes":[` + docsUIViewsNodes + `],"markdown":true,"imageFormats":["png","jpeg","gif","webp"],` +
		`"limits":{"nodes":2048,"depth":32,"snapshotBytes":1048576,"textBytes":65536,"mounts":32,"intentArgBytes":65536},"input":{"keyboard":true,"pointer":true,"text":true},` +
		`"claims":[{"name":"client.kind","value":"web"}]`
	docsUIViewsWeb           = docsUIViewsWebHead + `}`
	docsUIViewsDrawingClient = docsUIViewsWebHead + `,"drawing":{"profiles":["scene"],"shapes":4096,"pixels":0}}`
)

// docsUIViewsMount is one snapshot a client was sent, with its view as JSON text.
type docsUIViewsMount struct {
	snapshot map[string]any
	view     string
	rev      float64
}

func docsUIViewsSnapshot(t *testing.T, value any) docsUIViewsMount {
	t.Helper()
	snapshot, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("%v is not a snapshot", value)
	}
	view, err := json.Marshal(snapshot["view"])
	if err != nil {
		t.Fatal(err)
	}
	ref, _ := snapshot["mount"].(map[string]any)
	rev, _ := ref["rev"].(float64)
	return docsUIViewsMount{snapshot: snapshot, view: string(view), rev: rev}
}

// attach attaches with abilities and returns the attachment and the first mount the client is sent: the one of the
// attach reply, or the one the extension makes when the client arrives.
func docsUIViewsAttach(t *testing.T, c *rpcLines, id, abilities string) (attachment float64, mount docsUIViewsMount) {
	t.Helper()
	line, reply := c.request(`{"id":"` + id + `","type":"ui_view_attach","abilities":` + abilities + `}`)
	data, _ := reply["data"].(map[string]any)
	if reply["success"] != true {
		t.Fatalf("attach = %s", line)
	}
	attachment, _ = data["attachment"].(float64)
	if snapshots, _ := data["snapshots"].([]any); len(snapshots) > 0 {
		return attachment, docsUIViewsSnapshot(t, snapshots[0])
	}
	_, event := c.until("the mount the extension makes for the client", func(record map[string]any) bool { return record["type"] == "ui_view" })
	return attachment, docsUIViewsSnapshot(t, event["snapshot"])
}

// docsUIViewsRaise raises intent on mount and returns the handler's redraw, written before the reply, and the reply's data.
func docsUIViewsRaise(t *testing.T, c *rpcLines, attachment float64, mount docsUIViewsMount, node, intent, arg string) ([]docsUIViewsMount, map[string]any) {
	t.Helper()
	before, data := docsUIViewsRaiseAny(t, c, attachment, mount, node, intent, arg)
	if len(before) != 1 || before[0].rev != mount.rev+1 {
		t.Fatalf("intent %s: %d snapshots were written before the reply, want the handler's redraw at rev %v: %v", intent, len(before), mount.rev+1, before)
	}
	return before, data
}

// docsUIViewsRaiseAny raises intent on mount and returns the snapshots written before the reply and the reply's data.
func docsUIViewsRaiseAny(t *testing.T, c *rpcLines, attachment float64, mount docsUIViewsMount, node, intent, arg string) ([]docsUIViewsMount, map[string]any) {
	t.Helper()
	ref, _ := mount.snapshot["mount"].(map[string]any)
	nodeKey := ""
	if node != "" {
		nodeKey = fmt.Sprintf(`"nodeKey":%q,`, node)
	}
	c.send(fmt.Sprintf(`{"id":%q,"type":"ui_view_intent","attachment":%v,"plugin":%q,"mount":{"key":%q,"epoch":%v,"rev":%v},%s"intent":%q,"arg":%s}`,
		intent, attachment, mount.snapshot["plugin"], ref["key"], ref["epoch"], ref["rev"], nodeKey, intent, arg))
	var before []docsUIViewsMount
	line, reply := c.until("the reply of intent "+intent, func(record map[string]any) bool {
		if record["type"] == "ui_view" {
			before = append(before, docsUIViewsSnapshot(t, record["snapshot"]))
		}
		return record["type"] == "response" && record["id"] == intent && record["command"] == "ui_view_intent"
	})
	data, _ := reply["data"].(map[string]any)
	if reply["success"] != true || data["outcome"] != "done" {
		t.Fatalf("intent %s replied %s, want done", intent, line)
	}
	return before, data
}

func docsUIViewsWant(t *testing.T, what, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("%s = %s, want it to hold %q", what, got, w)
		}
	}
}

// TestDocsUIViewsPageAloneTeachesAGoCounter runs testdata/docs-ui-views-counter-go/extension.go, a Go extension written
// from the page alone by a reader without the source: a text view with a binding for the terminal, a markdown
// alternative for the web page, and for a client that draws the scene profile a drawing of one shape whose region raises
// the intent.
func TestDocsUIViewsPageAloneTeachesAGoCounter(t *testing.T) {
	if testing.Short() {
		t.Skip("starts pig and builds a Go extension")
	}
	source, err := os.ReadFile(filepath.Join("testdata", "docs-ui-views-counter-go", "extension.go"))
	if err != nil {
		t.Fatal(err)
	}
	root := docsUIViewsGoModule(t, "counter", string(source))
	c := startDocsUIViews(t, "-e", root)
	terminal, mount := docsUIViewsAttach(t, c, "terminal", docsUIViewsTerminal)
	docsUIViewsWant(t, "the terminal's counter", mount.view, "Count: 0. Press a to add one.")
	if mount.snapshot["alternative"] != nil || mount.snapshot["drawing"] != nil || mount.snapshot["title"] != "Counter" {
		t.Errorf("the terminal was sent %v, want the view titled Counter without a drawing", mount.snapshot)
	}
	redrawn, data := docsUIViewsRaise(t, c, terminal, mount, "", "counter.add", `{}`)
	docsUIViewsWant(t, "the terminal's counter after the binding's intent", redrawn[0].view, "Count: 1.")
	if fmt.Sprint(data["answer"]) != "map[count:1]" {
		t.Errorf("counter.add answered %v, want count 1", data["answer"])
	}
	c.end()

	c = startDocsUIViews(t, "-e", root)
	_, mount = docsUIViewsAttach(t, c, "web", docsUIViewsWeb)
	docsUIViewsWant(t, "the web page's counter", mount.view, `# Counter\n\nThe count is **0**.`)
	if mount.snapshot["alternative"] != 1.0 || mount.snapshot["drawing"] != nil {
		t.Errorf("the web page was sent %v, want alternative 1 without a drawing", mount.snapshot)
	}
	c.end()

	c = startDocsUIViews(t, "-e", root)
	able, mount := docsUIViewsAttach(t, c, "able", docsUIViewsDrawingClient)
	width := func(mount docsUIViewsMount) any {
		drawing, _ := mount.snapshot["drawing"].(map[string]any)
		shapes, _ := drawing["shapes"].([]any)
		regions, _ := drawing["regions"].([]any)
		if mount.snapshot["alternative"] != 1.0 || drawing["node"] != "chart" || len(shapes) != 1 || len(regions) != 1 {
			t.Fatalf("the client that draws scenes was sent %v, want alternative 1 with a drawing of one shape and one region in the node chart", mount.snapshot)
		}
		return shapes[0].(map[string]any)["width"]
	}
	if width(mount) != 10.0 {
		t.Errorf("the chart's bar is %v wide, want 10", width(mount))
	}
	redrawn, _ = docsUIViewsRaise(t, c, able, mount, "", "counter.add", `{}`)
	if width(redrawn[0]) != 20.0 {
		t.Errorf("after the region's intent the bar is %v wide, want 20", width(redrawn[0]))
	}
	c.end()
}

// docsUIViewsGoModule writes a Go extension, source in package name, as a module that takes the SDK of this tree, and
// returns its directory.
func docsUIViewsGoModule(t *testing.T, name, source string) string {
	t.Helper()
	sdkRoot, err := filepath.Abs(filepath.Join("..", "..", "extensions", "sdk"))
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(root, 0o750); err != nil {
		t.Fatal(err)
	}
	goMod := "module example.com/" + name + "\n\ngo 1.26\n\nrequire github.com/Pi-in-Go/PiG/extensions/sdk v0.0.0\n\nreplace github.com/Pi-in-Go/PiG/extensions/sdk => " + sdkRoot + "\n"
	for file, text := range map[string]string{"go.mod": goMod, "extension.go": source} {
		if err := os.WriteFile(filepath.Join(root, file), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}
