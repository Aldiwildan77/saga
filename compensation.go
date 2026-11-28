package saga

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

func (n *Node[I, O]) compensateNode(
	ctx context.Context,
	input any,
) error {
	if len(n.compensate.actions) == 0 {
		return nil
	}

	typedInput, ok := cast[I](input)
	if !ok {
		return fmt.Errorf(
			"compensation for %q: input type mismatch",
			n.name,
		)
	}

	return runCompensations(ctx, n, typedInput)
}

func rollback(ctx context.Context, record *Record) error {
	if record == nil {
		return nil
	}

	var errs []error

	switch record.Node.nodeKind() {
	case Task:
	case SequenceGroup:
		for _, v := range slices.Backward(record.Children) {
			if err := rollback(ctx, v); err != nil {
				errs = append(errs, err)
			}
		}
	case ParallelGroup:
		branchErrs := make([]error, len(record.Children))

		runConcurrently(len(record.Children), func(i int) {
			branchErrs[i] = rollback(ctx, record.Children[i])
		})

		errs = append(errs, branchErrs...)
	}

	if record.Succeeded {
		if err := record.Node.compensateNode(ctx, record.Input); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

func runCompensations[I, O any](
	ctx context.Context,
	node *Node[I, O],
	input I,
) error {
	actions := node.compensate.actions

	run := func(i int) error {
		_, err := actions[i](ctx, input)
		if err != nil {
			return ErrorCompensationActionFunc(node.name, err)
		}

		return nil
	}

	switch node.compensate.mode {
	case SequentialMode:
		var errs []error

		for i := range slices.Backward(actions) {
			if err := run(i); err != nil {
				errs = append(errs, err)
			}
		}

		return errors.Join(errs...)
	case ParallelMode:
		errs := make([]error, len(actions))

		runConcurrently(len(actions), func(i int) {
			errs[i] = run(i)
		})

		return errors.Join(errs...)
	default:
		return ErrorNoneMode
	}
}
