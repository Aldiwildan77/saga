// Package saga runs workflows built from typed steps and undoes the finished
// work when a step fails.
//
// Build tasks with Do, attach undo actions with Compensate, and compose them
// with Sequence, Parallel, and Nested:
//
//	flow := saga.Sequence(reserve, charge, ship)
//	err := saga.Run(ctx, flow, order)
//
// When a step fails, Run compensates every step that succeeded, latest first.
// Steps can share typed values with Yield and YieldValue.
package saga
