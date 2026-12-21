package subprocess

import (
	"context"
	"slices"
	"sync/atomic"
)

type recoveryMembersKey struct{}
type recoveryLifetimeKey struct{}

type recoveryLifetime struct {
	context  context.Context
	original context.Context
	cancel   context.CancelFunc
	stopHost func() bool
	refs     atomic.Int64
}

func (l *recoveryLifetime) release() {
	if l.refs.Add(-1) == 0 {
		l.cancel()
		l.stopHost()
	}
}

func (h *Host) newRecoveryLifetime(original context.Context) *recoveryLifetime {
	ctx, cancel := context.WithCancel(original)
	l := &recoveryLifetime{context: ctx, original: original, cancel: cancel, stopHost: context.AfterFunc(h.recoveryContext, cancel)}
	l.refs.Store(1)
	return l
}

// current resolves a capability for a new invocation after automatic recovery. An invocation already in progress retains its original connection and is never replayed. Explicit reload never links old capabilities to its replacement.
func (me *managedExt) current() *managedExt {
	for {
		next := me.replacement.Load()
		if next == nil {
			return me
		}
		me = next
	}
}

// planCells preserves explicit isolation and applies host-owned crash partitions: a native member whose own code
// ended a shared process runs isolated. transitionMu owns the diagnostic maps.
func (h *Host) planCells(configs []ExtConfig) []CellSpec {
	configs = slices.Clone(configs)
	for i, cfg := range configs {
		if isPackableFactory(cfg) && h.nativeFaults[cfg.Name] != "" {
			cfg.Isolation = "quarantined"
		}
		configs[i] = cfg
	}
	return PlanCells(configs, h.QuarantinedCells())
}
