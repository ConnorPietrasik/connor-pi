package tui

import (
	"regexp"
)

type assistantLabelBlock struct {
	Thinking bool   `json:"thinking"`
	Text     string `json:"text"`
}

type assistantLabelOp struct {
	Kind  string `json:"kind"`
	Value any    `json:"value"`
}

type assistantLabelProbe struct {
	Theme   string                `json:"theme"`
	Width   int                   `json:"width"`
	Hide    bool                  `json:"hide"`
	Label   *string               `json:"label"`
	Content []assistantLabelBlock `json:"content"`
	Ops     []assistantLabelOp    `json:"ops"`
}

var assistantLabelEscapes = regexp.MustCompile("\x1b(?:\\[[0-9;?]*[A-Za-z]|\\][^\x07]*\x07)")

// assistant-message.ts setHiddenThinkingLabel and setHideThinkingBlock against pinned Pi: a collapsed thinking run shows the
// current label (the empty string is a label), a visible one shows the thinking text, and each setter redraws the content.
