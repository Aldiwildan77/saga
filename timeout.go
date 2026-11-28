package saga

import (
	"context"
	"time"
)

// Timeout limits how long each attempt of a task may run. A zero or negative
// duration means no limit. The task must respect ctx for the limit to stop it.
func (n *Node[I, O]) Timeout(d time.Duration) *Node[I, O] {
	clone := n.clone()
	clone.timeout = d
	return clone
}

// withTimeout keeps the Yielder that ctx carries, which context.WithTimeout hides.
func withTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if d <= 0 {
		return ctx, func() {}
	}

	timeoutCtx, cancel := context.WithTimeout(ctx, d)

	if y, ok := ctx.(Yielder); ok {
		return &yieldScope{Context: timeoutCtx, values: y}, cancel
	}

	return timeoutCtx, cancel
}
