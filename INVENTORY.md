Junk inventory for the fork in /dockerx

We will keep: base functionality using a local OpenAI-style server (Radiance), Linux terminal TUI, and RPC mode. Everything else should be considered for removal.

Summary
The code base contains 8562 Go files, for a total of 1.4 million lines of code. Of that, 43% is production code (575,911 LOC) and the rest is tests (751,442 LOC).

The current PiG binary is built from 467 packages, and is 62MB in size. If we build with all build tags that remove features, we get a binary size of 54MB.

Production LOC vs test LOC by top-level directory
directory	production LOC	test LOC
ai	46993	74763
coding	164000	273358
tui	65570	107807
internal	188134	251958
mcp	10843	15093
agent	9426	23458
chord	6444	11225
schema	9971	5490
telemetry	3137	2798
piglets	4172	2369
extensions	57793	25650
examples	889	1418
docs	0	0
cmd	312	93
automation	108	0
third_party	9119	2962

1. KEEP: core
component	LOC	note
tui	65570	Linux terminal TUI
coding/cli	27244	terminal entry, flags, subcommands; --mode rpc and --listen Unix-socket RPC confirmed via --help
coding/rpcclient	1480	RPC client
internal/codingagent	101214	coding agent session, compaction, tools (bash, read, write, edit, grep, find, ls - tools subdir is 8356 LOC)
agent	9426	agent loop
schema	9971	schema
ai/openai_responses*	3227	OpenAI Responses API
ai/openai_completions*	287	OpenAI Completions API
plus ai/*openai* shared code (part of ai total of 46993)

2. STRIPPABLE: behind pig_strip_* build tags but still compiled into default binary
Note that all of these are opt-out features. That is, they're always built unless you add the build tag to exclude them.
feature	build tag	number of files
Model Context Protocol	pig_strip_mcp	38 (in mcp/, 10843 LOC, coding/mcpext, 7665 LOC, internal/mcpshared, 455 LOC and mcp/oauth)
Syntax highlighting	pig_strip_syntax_highlight	33 (tui/internal/hljs and tui highlight shims)
Extension Go SDK	pig_strip_extension_sdk_go	22 (coding/extension/pigsdk and internal/gosdkbundle sdk.zst)
Tool search	pig_strip_tool_search	15 (coding/extension/builtin/toolsearch)
Word dictionaries	pig_strip_word_dictionaries	13 (internal/wordsegmenter)
Export to HTML	pig_strip_export_html	12 (internal/codingagent/export, 1008 LOC, and coding/cli export flag)
Piglet builder	pig_strip_piglet_builder	3 (just coding/cli piglet build/publish command - the piglet runtime is much larger, see below)
Llama.cpp	pig_strip_llama_cpp	0 production files - dead build tag. Referenced only in tests and internal/pigstrip

3. CUT CANDIDATES: in default binary with no build tag
component	LOC	note
Extension system	coding/extension 70923 + coding/extensionset 216 + extensions/sdk 57793	see below for coupling and breakdown
Piglet runtime	coding/piglet 13881 + coding/pigletbuild 6062 + internal/pigstrip 399	piglet runtime woven into startup - coding/cli/active_piglet_source.go sets env from piglet.ActiveSource* and binarypiglet reports closed/piglet-binary state
coding/piglogin	1492	cosmetic "mascot/art" login extension - login flow itself is separate
Telemetry	package 3137 + ai/telemetry.go 345	CUT 2026-12-21: no exporter, no caller ever set a parent span; only the in-memory test adapter existed. Removed telemetry/, ai/telemetry.go and the Telemetry option fields.
ai/images*	223	image generation registry
ai/classifier*	958	classifier models (catalog is empty, so these reach accessors only via extension registration)
ai/faux*	1370	fake/test provider - not verified if linked into the binary
internal/packagemanager	3501	
internal/npmpublish	499	
coding/packagecontent	5798	
chord	6444	found only 1 non-test importer outside of chord/ - internal/codingagent/uncaught_goroutine.go - verify before cutting
internal/photonimage	17069	linked into the binary. verify before cutting
internal/latex	2072	linked into the binary. verify before cutting
ai/auth_*	fair bit of 46993	credential store, reload, locking - scope beyond env-key/models.json not audited
Self-update / ACP	coding/cli/self_update.go, coding/cli/acp_install.go	verify before cutting

4. CORE PLUMBING - KEEP UNLESS PROVEN OTHERWISE
component	LOC	note
internal/typebox	7690	JSON schema validation
internal/yaml12	6226	YAML parsing
internal/screenwriter	2458	
internal/minimatch	1779	
internal/jv	1731	
internal/nodespawn	1665	
internal/nodeurl	1601	
internal/jsstring	1484	
internal/sessionentry	1418	
internal/testenv	3025	test support
coding/uiview	3212	
coding/source	870	
coding/hookconfig	71	
coding/secretresolver	74	

5. NOT IN THE BINARY: separate binaries, modules and artifacts
component	LOC	note
internal/evals	5904	linked only into cmd/pig-evals and cmd/pig-eval-extension
piglets/standard	4172 prod LOC	separate Go module (not in go.work) - contains an angry-pigs terminal game (extensions/pigrunner)
examples/extensions/plan-mode	not separately measured	nested Go module
cmd/generate-schemas	not separately measured	tooling only
ref/	314M	gitignored
tmp/	488M	gitignored
bin/	62M	gitignored

6. Coupling warnings and cut order
Coding agent extension system
The extension system is not a leaf node. It's coupled to the session code and vice versa.
coding/extension/host/subprocess is the largest subsystem (45944 LOC)
coding/extension/host/runtimecell	4801 LOC
coding/extension/host/inproc	3844 LOC
coding/extension/host/cellpack	950 LOC
coding/extension/host/fusepack	201 LOC
coding/extension/host/invocation	141 LOC
extensions/sdk (57793 LOC) linked into the binary via coding/session_graph*.go and coding/session_extension*.go
coding root files session_graph.go, session_tree.go, session_boundaries.go, session_graph_model_runtime.go etc. import extensions/sdk directly
~9000 LOC in coding/session_graph*.go and coding/session_extension*.go are coupled to extensions/sdk and session core
Suggested cut order
Start with "not in the binary" - piglets/standard, examples/extensions/plan-mode, cmd/generate-schemas, internal/evals
Then the "strippable" features - mcp, syntax highlighting, Go SDK, tool search, word dictionaries, HTML export. Also remove the dead pig_strip_llama_cpp build tag (0 production files)
Then verify the purpose of internal/photonimage, internal/latex, chord, telemetry and ai/auth_*
Remove coding/piglet, coding/pigletbuild and coding/piglogin
Last, attempt to decouple the extension system from the coding agent session

Verified on 2026-12-21 that all tests are passing (make test, go vet, make vet-stripped, extensions/sdk and piglets/standard separately)
