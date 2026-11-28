package saga_test

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Aldiwildan77/saga"
)

type Order struct {
	ID string
}

type Customer struct {
	ID string
}

func ExampleRun() {
	flow := saga.Sequence(
		saga.Do[Order, Order]("validate", func(_ context.Context, order Order) (Order, error) {
			fmt.Println("validate", order.ID)
			return order, nil
		}),
		saga.Do[Order, Order]("charge", func(_ context.Context, order Order) (Order, error) {
			fmt.Println("charge", order.ID)
			return order, nil
		}),
	)

	err := saga.Run(context.Background(), flow, Order{ID: "order-1"})
	fmt.Println(err)
	// Output:
	// validate order-1
	// charge order-1
	// <nil>
}

func ExampleNode_Compensate() {
	reserve := saga.Do[Order, Order]("reserve", func(_ context.Context, order Order) (Order, error) {
		fmt.Println("reserve", order.ID)
		return order, nil
	}).Compensate(saga.SequentialCompensations[Order](func(_ context.Context, order Order) (any, error) {
		fmt.Println("release", order.ID)
		return nil, nil
	}))

	charge := saga.Do[Order, Order]("charge", func(_ context.Context, order Order) (Order, error) {
		return order, errors.New("card declined")
	})

	err := saga.Run(context.Background(), saga.Sequence(reserve, charge), Order{ID: "order-1"})

	var stepErr *saga.StepError
	if errors.As(err, &stepErr) {
		fmt.Println("failed step:", stepErr.Step)
	}
	// Output:
	// reserve order-1
	// release order-1
	// failed step: charge
}

func ExampleNode_Retry() {
	errBusy := errors.New("gateway busy")
	attempts := 0

	charge := saga.Do[Order, Order]("charge", func(_ context.Context, order Order) (Order, error) {
		attempts++
		if attempts < 3 {
			return order, errBusy
		}

		return order, nil
	}).Retry(saga.RetryPolicy{
		MaxAttempts: 3,
		Backoff:     saga.ExponentialBackoff,
		Delay:       time.Millisecond,
		RetryIf: func(err error) bool {
			return errors.Is(err, errBusy)
		},
	})

	err := saga.Run(context.Background(), charge, Order{ID: "order-1"})
	fmt.Println(attempts, err)
	// Output: 3 <nil>
}

func ExampleYield() {
	flow := saga.Sequence(
		saga.Do[Order, Order]("lookup", func(ctx context.Context, order Order) (Order, error) {
			saga.Yield(ctx.(saga.Yielder), Customer{ID: "cust-42"})
			return order, nil
		}),
		saga.Do[Order, Order]("ship", func(ctx context.Context, order Order) (Order, error) {
			customer, err := saga.YieldValue[Customer](ctx.(saga.Yielder))
			fmt.Println("ship", order.ID, "to", customer.ID)
			return order, err
		}),
	)

	err := saga.Run(context.Background(), flow, Order{ID: "order-1"})
	fmt.Println(err)
	// Output:
	// ship order-1 to cust-42
	// <nil>
}

func ExampleValidate() {
	flow := saga.Sequence(
		saga.Do[Order, Order]("reserve", nil),
		saga.Parallel(),
	)

	fmt.Println(saga.Validate(flow))
	// Output:
	// step "reserve" has no execute function
	// group has no children: parallel
}

func ExampleVisualize() {
	step := func(name string) *saga.Node[Order, Order] {
		return saga.Do[Order, Order](name, func(_ context.Context, order Order) (Order, error) {
			return order, nil
		})
	}

	release := func(context.Context, Order) (any, error) { return nil, nil }

	flow := saga.Sequence(
		step("validate"),
		saga.Nested("prepare", step("reserve").Compensate(saga.SequentialCompensations[Order](release))),
		saga.Parallel(step("charge"), step("ship")),
	)

	tree, err := saga.Visualize(flow)
	fmt.Print(tree)
	fmt.Println(err)
	// Output:
	// sequence
	// ├── validate
	// ├── nested prepare
	// │   └── reserve [compensate: sequential x1]
	// └── parallel
	//     ├── charge
	//     └── ship
	// <nil>
}
