package ai

// postAfter runs fn in the hops-th microtask generation after the caller.
func postAfter(executor *continuationExecutor, hops int, fn func()) {
	executor.post(func() {
		if hops <= 1 {
			fn()
			return
		}
		postAfter(executor, hops-1, fn)
	})
}
