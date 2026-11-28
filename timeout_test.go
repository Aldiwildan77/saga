package saga

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func waitForCancel(ctx context.Context, _ struct{}) (struct{}, error) {
	<-ctx.Done()
	return struct{}{}, ctx.Err()
}

func TestTimeoutFailsStepAndCompensates(t *testing.T) {
	var released atomic.Int32

	reserve := Do("reserve", func(context.Context, struct{}) (struct{}, error) {
		return struct{}{}, nil
	}).Compensate(SequentialCompensations(
		func(context.Context, struct{}) (any, error) {
			released.Add(1)
			return nil, nil
		},
	))

	slow := Do("charge", waitForCancel).Timeout(10 * time.Millisecond)

	err := Run(context.Background(), Sequence(reserve, slow), struct{}{})

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline exceeded, got %v", err)
	}

	var stepErr *StepError
	if !errors.As(err, &stepErr) || stepErr.Step != "charge" {
		t.Fatalf("expected step error for charge, got %v", err)
	}

	if released.Load() != 1 {
		t.Fatalf("got %d compensations, want 1", released.Load())
	}
}

func TestTimeoutKeepsYieldContext(t *testing.T) {
	type customer struct{ ID string }

	flow := Sequence(
		Do("lookup", func(ctx context.Context, _ struct{}) (struct{}, error) {
			y, ok := ctx.(Yielder)
			if !ok {
				return struct{}{}, errors.New("context is not yield-enabled")
			}

			Yield(y, customer{ID: "cust-42"})
			return struct{}{}, nil
		}).Timeout(time.Second),
		Do("ship", func(ctx context.Context, _ struct{}) (string, error) {
			c, err := YieldValue[customer](ctx.(Yielder))
			return c.ID, err
		}),
	)

	if err := Run(context.Background(), flow, struct{}{}); err != nil {
		t.Fatal(err)
	}
}

func TestTimeoutDoesNotChangeOriginalNode(t *testing.T) {
	original := Do("charge", waitForCancel)
	_ = original.Timeout(time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)

	err := Run(ctx, original, struct{}{})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected original node without timeout, got %v", err)
	}
}
