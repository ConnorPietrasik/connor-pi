package tools

import (
	"context"
	"sync"
)

// pi: packages/coding-agent/src/core/tools/bash.ts

// firstOutputOperations runs commands through the wrapped operations and calls onFirstOutput once, after the first output reached the
// tool.
type firstOutputOperations struct {
	BashOperations
	onFirstOutput func()
}

func (o firstOutputOperations) Exec(ctx context.Context, command, cwd string, opts BashOperationsExecOptions) (BashOperationsResult, error) {
	onData := opts.OnData
	var once sync.Once
	opts.OnData = func(chunk []byte) {
		onData(chunk)
		once.Do(o.onFirstOutput)
	}
	return o.BashOperations.Exec(ctx, command, cwd, opts)
}
