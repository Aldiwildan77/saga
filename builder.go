package saga

import (
	"context"
	"time"
)

// Action is the work of a task. It receives the output of the step before it.
type Action[I, O any] func(ctx context.Context, input I) (O, error)

// Mode sets how the actions of a CompensationPlan run.
type Mode uint8

const (
	SequentialMode Mode = iota
	ParallelMode
)

// Kind tells tasks and groups apart.
type Kind uint8

const (
	Task Kind = iota
	SequenceGroup
	ParallelGroup
)

type nodeRunner interface {
	nodeKind() Kind
	nodeName() string
	run(context.Context, any) (*Record, error)
	compensateNode(context.Context, any) error
	describe() nodeDescription
}

type nodeDescription struct {
	name          string
	kind          Kind
	children      []nodeRunner
	executable    bool
	mode          Mode
	compensations int
	nilActions    int
	timeout       time.Duration
	maxAttempts   int
}

func (n *Node[I, O]) describe() nodeDescription {
	nilActions := 0
	for _, action := range n.compensate.actions {
		if action == nil {
			nilActions++
		}
	}

	return nodeDescription{
		name:          n.name,
		kind:          n.kind,
		children:      n.children,
		executable:    n.execute != nil,
		mode:          n.compensate.mode,
		compensations: len(n.compensate.actions),
		nilActions:    nilActions,
		timeout:       n.timeout,
		maxAttempts:   n.retry.MaxAttempts,
	}
}

func (n *Node[I, O]) nodeKind() Kind {
	return n.kind
}

func (n *Node[I, O]) nodeName() string {
	return n.name
}

// CompensationPlan holds the compensating actions of a node and how they run.
// Build one with SequentialCompensations or ParallelCompensations.
type CompensationPlan[I any] struct {
	mode    Mode
	actions []Action[I, any]
}

// Node is a task built with Do, or a group built with Sequence, Parallel, or
// Nested. Its methods return a changed copy, so one node can be reused in
// several workflows.
type Node[I, O any] struct {
	name       string
	kind       Kind
	execute    Action[I, O]
	compensate CompensationPlan[I]
	children   []nodeRunner
	timeout    time.Duration
	retry      RetryPolicy
}

func (n *Node[I, O]) clone() *Node[I, O] {
	clone := *n
	clone.children = append([]nodeRunner(nil), n.children...)
	return &clone
}

// Compensate returns a copy of n that runs plan when a later step fails. Each
// action receives the input of n.
func (n *Node[I, O]) Compensate(plan CompensationPlan[I]) *Node[I, O] {
	clone := n.clone()
	clone.compensate = CompensationPlan[I]{
		mode:    plan.mode,
		actions: append([]Action[I, any](nil), plan.actions...),
	}

	return clone
}

func group(kind Kind, nodes ...nodeRunner) *Node[any, any] {
	return &Node[any, any]{
		kind:     kind,
		children: append([]nodeRunner(nil), nodes...),
	}
}

// Do creates a task named name that runs fn.
func Do[I, O any](name string, fn Action[I, O]) *Node[I, O] {
	return &Node[I, O]{
		name:    name,
		kind:    Task,
		execute: fn,
	}
}

// Sequence runs nodes in order. Each node receives the output of the node
// before it, and the sequence outputs the result of its last node.
func Sequence(nodes ...nodeRunner) *Node[any, any] {
	return group(SequenceGroup, nodes...)
}

// Parallel runs nodes at the same time. Every node receives the same input, and
// the group outputs a []any that holds each node's result in order.
func Parallel(nodes ...nodeRunner) *Node[any, any] {
	return group(ParallelGroup, nodes...)
}

// SequentialCompensations runs actions one at a time in reverse order, so the
// last action runs first. Every action runs even when one fails.
func SequentialCompensations[I any](
	actions ...Action[I, any],
) CompensationPlan[I] {
	return CompensationPlan[I]{
		mode:    SequentialMode,
		actions: append([]Action[I, any](nil), actions...),
	}
}

// ParallelCompensations runs actions at the same time.
func ParallelCompensations[I any](
	actions ...Action[I, any],
) CompensationPlan[I] {
	return CompensationPlan[I]{
		mode:    ParallelMode,
		actions: append([]Action[I, any](nil), actions...),
	}
}

// Nested is a named Sequence. The name appears in Validate and Visualize output.
func Nested(
	name string,
	nodes ...nodeRunner,
) *Node[any, any] {
	node := group(SequenceGroup, nodes...)
	node.name = name
	return node
}
