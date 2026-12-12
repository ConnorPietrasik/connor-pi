package tui

import ()

type loaderRenderStep struct {
	Message *string `json:"message"`
	Ticks   int     `json:"ticks"`
}

type loaderRenderProbe struct {
	Message   string             `json:"message"`
	Indicator map[string]any     `json:"indicator"`
	Steps     []loaderRenderStep `json:"steps"`
	Widths    []int              `json:"widths"`
}
