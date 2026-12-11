// SPDX-License-Identifier: MIT

package extension

import ()

type execOutcome struct {
	Stdout    string `json:"stdout,omitempty"`
	Stderr    string `json:"stderr,omitempty"`
	Code      int    `json:"code"`
	Killed    bool   `json:"killed"`
	Truncated bool   `json:"truncated"`
	Thrown    string `json:"thrown,omitempty"`
}

type execScenario struct {
	Command   string   `json:"command"`
	Args      []string `json:"args"`
	CWD       string   `json:"cwd"`
	Timeout   *float64 `json:"timeout,omitempty"`
	MaxBuffer *float64 `json:"maxBuffer,omitempty"`
	Aborted   bool     `json:"aborted,omitempty"`
	// AbortWhenFile aborts the call's signal once the command has created that file (testdata/exec.mjs removes it first), so the abort comes while the
	// command runs.
	AbortWhenFile string `json:"abortWhenFile,omitempty"`
	// ExactCode marks a truncated row whose code is not a race, so that TestExecCommandMatchesPi compares it like the code of any other row.
	ExactCode bool `json:"-"`
	// AllowedCodes, when non-empty, accepts any listed code on each side in the main loop (while still comparing stdout, stderr, killed and truncated
	// exactly) without going through the truncated-code sampler.
	AllowedCodes []int `json:"-"`
}
