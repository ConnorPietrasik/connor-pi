//go:build !pig_strip_node_extensions

package subprocess

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestNodeLibraryImportDefersUnusedNativeSegmenters(t *testing.T) {
	root := filepath.Join(findModuleRoot(t), "coding", "extension", "host", "subprocess", "runtime-node")
	script := `import assert from "node:assert/strict";
import {pathToFileURL} from "node:url";
import {join} from "node:path";
let allow=false;
const created=[];
const Segmenter=Intl.Segmenter;
Intl.Segmenter=new Proxy(Segmenter,{construct(target,args,newTarget){
 assert.ok(allow,"unused native segmenter constructed at library import");
 created.push(args[1].granularity);
 return Reflect.construct(target,args,newTarget);
}});
const tui=await import("@earendil-works/pi-tui");
assert.equal(tui.visibleWidth("plain"),5);
assert.deepEqual(created,[]);
allow=true;
const utils=await import(pathToFileURL(join(process.argv[1],"shims/pi-dist/pi-tui/utils.js")));
const grapheme=utils.getGraphemeSegmenter();
const word=utils.getWordSegmenter();
assert.ok(grapheme instanceof Segmenter);
assert.ok(word instanceof Segmenter);
assert.equal(utils.getGraphemeSegmenter(),grapheme);
assert.equal(utils.getWordSegmenter(),word);
assert.deepEqual([...grapheme.segment("e\u0301🙂")].map(x=>x.segment),["e\u0301","🙂"]);
assert.deepEqual([...word.segment("one two")].map(x=>x.segment),["one"," ","two"]);
assert.deepEqual(created,["grapheme","word"]);
assert.equal(tui.visibleWidth("e\u0301🙂"),3);
`
	cmd := exec.CommandContext(t.Context(), "node", "--import", registerLoaderURL(t, root), "--input-type=module", "-e", script, root)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("segmenter import boundary: %v\n%s", err, output)
	}
}

func TestNodeEmojiWidthLoadsTheOriginalExpressionOnlyWhenNeeded(t *testing.T) {
	root := filepath.Join(findModuleRoot(t), "coding", "extension", "host", "subprocess", "runtime-node")
	script := `import assert from "node:assert/strict";
import {registerHooks} from "node:module";
let allow=false,loaded=false;
registerHooks({load(url,context,next) {
 if(url.endsWith("/pi-tui-emoji.mjs")){assert.ok(allow,"unused Unicode emoji set compiled at import");loaded=true;}
 return next(url,context);
}});
const tui=await import("@earendil-works/pi-tui");
assert.deepEqual(new tui.Text("plain",1,0).render(8),[" plain  "]);
assert.equal(tui.visibleWidth("ascii"),5);
assert.equal(loaded,false);
allow=true;
for(const value of ["😀","🇺🇸","👩🏽‍💻","❤️"])assert.equal(tui.visibleWidth(value),2);
assert.ok(loaded,"emoji width bypassed Pi's RGI expression");
`
	cmd := exec.CommandContext(t.Context(), "node", "--import", registerLoaderURL(t, root), "--input-type=module", "-e", script)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("emoji width import boundary: %v\n%s", err, output)
	}
}
