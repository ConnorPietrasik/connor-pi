package codingagent

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

type treeOracleNode struct {
	Entry          json.RawMessage   `json:"entry"`
	Children       []*treeOracleNode `json:"children"`
	Label          string            `json:"label,omitempty"`
	LabelTimestamp string            `json:"labelTimestamp,omitempty"`
}

type treeOracleProbe struct {
	Theme           string            `json:"theme"`
	Width           int               `json:"width"`
	Height          int               `json:"height"`
	Tree            []*treeOracleNode `json:"tree"`
	Leaf            string            `json:"leaf,omitempty"`
	InitialSelected string            `json:"initialSelected,omitempty"`
	Filter          string            `json:"filter,omitempty"`
	//portlint:allow emptydrop the oracle input treats an absent map and an empty map alike, so nothing observable depends on the difference
	Bindings map[string][]string `json:"bindings,omitempty"`
	Keys     []string            `json:"keys"`
	// afterBuild runs in replayTreeContract between building the selector and the first frame; no oracle input carries it.
	afterBuild func()
}

type treeOracleResult struct {
	Steps  [][]string `json:"steps"`
	Frames [][]string `json:"frames"`
}

func treeOracleFixtures() map[string][]*treeOracleNode {
	user := func(id, parent, text string) json.RawMessage {
		return json.RawMessage(fmt.Sprintf(`{"type":"message","id":%q,"parentId":%s,"timestamp":"2018-02-01T10:00:00.000Z","message":{"role":"user","content":%q,"timestamp":1517479200000}}`, id, jsonParent(parent), text))
	}
	assistant := func(id, parent, text string) json.RawMessage {
		return json.RawMessage(fmt.Sprintf(`{"type":"message","id":%q,"parentId":%s,"timestamp":"2018-02-01T10:01:00.000Z","message":{"role":"assistant","content":[{"type":"text","text":%q}],"api":"openai-responses","provider":"openai","model":"m","usage":{"input":1,"output":1,"cacheRead":0,"cacheWrite":0,"totalTokens":2,"cost":{"input":0,"output":0,"cacheRead":0,"cacheWrite":0,"total":0}},"stopReason":"stop","timestamp":1517479260000}}`, id, jsonParent(parent), text))
	}
	toolResult := func(id, parent, text string) json.RawMessage {
		return json.RawMessage(fmt.Sprintf(`{"type":"message","id":%q,"parentId":%s,"timestamp":"2018-02-01T10:02:00.000Z","message":{"role":"toolResult","toolCallId":"c1","toolName":"bash","content":[{"type":"text","text":%q}],"isError":false,"timestamp":1517479320000}}`, id, jsonParent(parent), text))
	}
	modelChange := func(id, parent string) json.RawMessage {
		return json.RawMessage(fmt.Sprintf(`{"type":"model_change","id":%q,"parentId":%s,"timestamp":"2018-02-01T10:03:00.000Z","provider":"openai","modelId":"gpt"}`, id, jsonParent(parent)))
	}
	node := func(entry json.RawMessage, kids ...*treeOracleNode) *treeOracleNode {
		return &treeOracleNode{Entry: entry, Children: append([]*treeOracleNode{}, kids...)}
	}
	labeled := func(n *treeOracleNode, label string) *treeOracleNode {
		n.Label, n.LabelTimestamp = label, "2018-02-01T10:30:00.000Z"
		return n
	}
	linear := node(user("u1", "", "first question about parsers"), node(assistant("a1", "u1", "answer about parsers"),
		node(user("u2", "a1", "second question on deploy"), node(assistant("a2", "u2", "answer on deploy")))))
	branched := node(user("u1", "", "start project"), node(assistant("a1", "u1", "plan"),
		labeled(node(user("u2", "a1", "branch one request"), node(assistant("a2", "u2", "branch one done"), node(user("u3", "a2", "follow up one"), node(assistant("a3", "u3", "follow up answer")))),
			node(toolResult("t1", "u2", "tool output text"))), "milestone"),
		node(modelChange("m1", "a1"), node(user("u4", "m1", "branch two request"), node(assistant("a4", "u4", "branch two done"))),
			node(user("u5", "m1", "branch two alternative"))),
		node(user("u6", "a1", "branch three"))))
	long := node(user("l0", "", "long chain start"))
	cur := long
	for i := 1; i <= 14; i++ {
		var e json.RawMessage
		if i%2 == 1 {
			e = assistant(fmt.Sprintf("l%d", i), fmt.Sprintf("l%d", i-1), fmt.Sprintf("assistant line %d", i))
		} else {
			e = user(fmt.Sprintf("l%d", i), fmt.Sprintf("l%d", i-1), fmt.Sprintf("user line %d", i))
		}
		next := node(e)
		cur.Children = append(cur.Children, next)
		cur = next
	}
	// Every level forks, so the indent grows past a narrow terminal and the selected row's anchor scrolls the body sideways.
	deep := node(user("d0", "", "deep chain start with a long enough text to overflow a narrow terminal"))
	tip := deep
	for i := 1; i <= 12; i++ {
		fork := node(user(fmt.Sprintf("f%d", i), fmt.Sprintf("d%d", i-1), fmt.Sprintf("side branch %d with its own long request text", i)))
		next := node(assistant(fmt.Sprintf("d%d", i), fmt.Sprintf("d%d", i-1), fmt.Sprintf("chain answer %d that keeps going for a long while", i)))
		tip.Children = append(tip.Children, fork, next)
		tip = next
	}
	return map[string][]*treeOracleNode{
		"deep":     {deep},
		"linear":   {linear},
		"branched": {branched},
		"multi":    {linear, node(user("x1", "", "second root"), node(assistant("x2", "x1", "second root answer")))},
		"long":     {long},
		"empty":    {},
	}
}

func jsonParent(parent string) string {
	if parent == "" {
		return "null"
	}
	return fmt.Sprintf("%q", parent)
}

var styleSGR = regexp.MustCompile("\x1b\\[(?:[0-6]|[8-9]|[1-9][0-9]|[34]8;[0-9;]+|2[0-5])?m")

// visibleText drops every style sequence except the cursor's inverse video and ignores trailing blanks. Only the first-time-setup oracle uses it; the tree, scoped-model, settings and submenu oracles compare frames byte for byte.
func visibleText(frames [][]string) [][]string {
	out := make([][]string, len(frames))
	for i, frame := range frames {
		out[i] = make([]string, len(frame))
		for j, line := range frame {
			out[i][j] = strings.TrimRight(styleSGR.ReplaceAllString(line, ""), " ")
		}
	}
	return out
}
