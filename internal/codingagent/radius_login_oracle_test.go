package codingagent

// pi: packages/coding-agent/src/modes/interactive/components/radius-login-selector.ts

import ()

type radiusLoginProbe struct {
	Theme     string         `json:"theme"`
	TrueColor bool           `json:"trueColor"`
	Title     string         `json:"title"`
	Options   []string       `json:"options"`
	Radius    map[string]any `json:"radius"`
	Downs     int            `json:"downs"`
	ElapsedMs int            `json:"elapsedMs"`
	Width     int            `json:"width"`
}
