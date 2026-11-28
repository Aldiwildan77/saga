package saga

import (
	"context"
	"errors"
	"fmt"
)

// Run runs root with input. Every step receives a Yielder as its context, so
// steps can share values with Yield and YieldValue.
//
// When a step fails, Run compensates every step that succeeded, latest first,
// and returns the step error joined with any compensation errors. Compensation
// runs on a context that is not cancelled with ctx and can still read yielded
// values.
func Run[I any](
	ctx context.Context,
	root nodeRunner,
	input I,
) error {
	if isNil(root) {
		return ErrorRootEmpty
	}

	if ctx == nil {
		ctx = context.Background()
	}

	yieldCtx := NewYieldContext(ctx)
	record, err := root.run(yieldCtx, input)
	if err == nil {
		return nil
	}

	// Compensations keep the yielded values of the run.
	rollbackCtx := &yieldScope{Context: context.WithoutCancel(yieldCtx), values: yieldCtx}
	rollbackErr := rollback(rollbackCtx, record)

	return errors.Join(err, rollbackErr)
}

func (n *Node[I, O]) run(
	ctx context.Context,
	input any,
) (*Record, error) {
	record := &Record{
		Node:  n,
		Input: input,
	}

	if err := ctx.Err(); err != nil {
		return record, err
	}

	switch n.kind {
	case Task:
		if n.execute == nil {
			return record, ErrorNodeNoExecuteFunc(n.name)
		}

		typedInput, ok := cast[I](input)
		if !ok {
			return record, fmt.Errorf(
				"step %q: input type mismatch: got %T",
				n.name,
				input,
			)
		}

		output, err := n.executeWithRetry(ctx, typedInput)
		if err != nil {
			return record, ErrorNodeExecutedFunc(n.name, err)
		}

		record.Result = output
		record.Succeeded = true
		return record, nil

	case SequenceGroup:
		current := input

		for _, child := range n.children {
			childRecord, err := n.runChild(ctx, child, current)
			record.Children = append(record.Children, childRecord)

			if err != nil {
				return record, fmt.Errorf(
					"%w: %w",
					ErrorSequenceType,
					err,
				)
			}

			current = childRecord.Result
		}

		record.Result = current
		record.Succeeded = true
		return record, nil

	case ParallelGroup:
		results := make([]*Record, len(n.children))
		errs := make([]error, len(n.children))

		runConcurrently(len(n.children), func(i int) {
			results[i], errs[i] = n.runChild(ctx, n.children[i], input)
		})

		record.Children = results

		var failures []error

		for i, err := range errs {
			if err != nil {
				failures = append(
					failures,
					fmt.Errorf("branch %d: %w", i, err),
				)
			}
		}

		if len(failures) > 0 {
			return record, fmt.Errorf(
				"%w: %w",
				ErrorParallelType,
				errors.Join(failures...),
			)
		}

		outputs := make([]any, len(results))
		for i, childRecord := range results {
			outputs[i] = childRecord.Result
		}

		record.Result = outputs
		record.Succeeded = true
		return record, nil

	default:
		return record, ErrorNoneKind
	}
}

func (n *Node[I, O]) attempt(ctx context.Context, input I) (O, error) {
	ctx, cancel := withTimeout(ctx, n.timeout)
	defer cancel()

	return n.execute(ctx, input)
}

func (n *Node[I, O]) runChild(ctx context.Context, child nodeRunner, input any) (*Record, error) {
	if isNil(child) {
		return nil, fmt.Errorf("%w: %s", ErrorNilChild, groupName(n.describe()))
	}

	return child.run(ctx, input)
}
