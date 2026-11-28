package saga

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func passTask(name string) *Node[struct{}, struct{}] {
	return Do(name, func(context.Context, struct{}) (struct{}, error) {
		return struct{}{}, nil
	})
}

func TestRunNilChildReturnsError(t *testing.T) {
	for name, flow := range map[string]*Node[any, any]{
		"sequence": Sequence(passTask("a"), nil),
		"parallel": Parallel(passTask("a"), nil),
	} {
		t.Run(name, func(t *testing.T) {
			err := Run(context.Background(), flow, struct{}{})

			if !errors.Is(err, ErrorNilChild) {
				t.Fatalf("expected nil child error, got %v", err)
			}
		})
	}
}

func TestTypedNilStepDoesNotPanic(t *testing.T) {
	missing, _ := DoFrom[struct{}, struct{}](NewRegistry(), "missing")
	flow := Sequence(passTask("a"), missing)

	if err := Validate(flow); !errors.Is(err, ErrorNilChild) {
		t.Fatalf("Validate: expected nil child error, got %v", err)
	}

	if _, err := Visualize(flow); !errors.Is(err, ErrorNilChild) {
		t.Fatalf("Visualize: expected nil child error, got %v", err)
	}

	if err := DetectCycles(flow); err != nil {
		t.Fatalf("DetectCycles: expected nil child to be skipped, got %v", err)
	}

	if err := Run(context.Background(), flow, struct{}{}); !errors.Is(err, ErrorNilChild) {
		t.Fatalf("Run: expected nil child error, got %v", err)
	}

	if err := Validate(missing); !errors.Is(err, ErrorRootEmpty) {
		t.Fatalf("Validate root: expected root empty error, got %v", err)
	}
}

func TestVisualizeNilChildReturnsError(t *testing.T) {
	if _, err := Visualize(Sequence(passTask("a"), nil)); !errors.Is(err, ErrorNilChild) {
		t.Fatalf("expected nil child error, got %v", err)
	}
}

func TestPanicInParallelBranchReachesCaller(t *testing.T) {
	flow := Parallel(
		passTask("reserve"),
		Do("charge", func(context.Context, struct{}) (struct{}, error) {
			panic("gateway exploded")
		}),
	)

	defer func() {
		if r := recover(); r != "gateway exploded" {
			t.Fatalf("got panic %v, want %q", r, "gateway exploded")
		}
	}()

	_ = Run(context.Background(), flow, struct{}{})
	t.Fatal("expected the panic to reach the caller")
}

func TestPanicInParallelCompensationReachesCaller(t *testing.T) {
	flow := Sequence(
		passTask("reserve").Compensate(ParallelCompensations(
			func(context.Context, struct{}) (any, error) { panic("release exploded") },
		)),
		Do("charge", func(context.Context, struct{}) (struct{}, error) {
			return struct{}{}, errors.New("declined")
		}),
	)

	defer func() {
		if r := recover(); r != "release exploded" {
			t.Fatalf("got panic %v, want %q", r, "release exploded")
		}
	}()

	_ = Run(context.Background(), flow, struct{}{})
	t.Fatal("expected the panic to reach the caller")
}

func TestNilIntoInterfaceInput(t *testing.T) {
	var compensatedWith any = "not called"

	flow := Sequence(
		Do("produce", func(context.Context, struct{}) (any, error) {
			return nil, nil
		}),
		Do("consume", func(_ context.Context, in any) (any, error) {
			return in, nil
		}).Compensate(SequentialCompensations(func(_ context.Context, in any) (any, error) {
			compensatedWith = in
			return nil, nil
		})),
		Do("fail", func(context.Context, any) (any, error) {
			return nil, errors.New("declined")
		}),
	)

	err := Run(context.Background(), flow, struct{}{})

	if errors.Is(err, ErrorCompensation) || !errors.Is(err, ErrorSequenceType) {
		t.Fatalf("expected only the fail step error, got %v", err)
	}

	if compensatedWith != nil {
		t.Fatalf("compensation got %v, want nil", compensatedWith)
	}
}

func TestYieldNilInterfaceValue(t *testing.T) {
	y := NewYieldContext(context.Background())
	Yield[error](y, nil)

	got, err := YieldValue[error](y)
	if err != nil || got != nil {
		t.Fatalf("got %v, %v, want nil, nil", got, err)
	}
}

func TestCompensationCanReadYieldedValues(t *testing.T) {
	type chargeID string
	var got chargeID

	flow := Sequence(
		Do("charge", func(ctx context.Context, _ struct{}) (struct{}, error) {
			Yield(ctx.(Yielder), chargeID("ch_1"))
			return struct{}{}, nil
		}).Compensate(SequentialCompensations(func(ctx context.Context, _ struct{}) (any, error) {
			y, ok := ctx.(Yielder)
			if !ok {
				return nil, errors.New("compensation context is not yield-enabled")
			}

			var err error
			got, err = YieldValue[chargeID](y)
			return nil, err
		})),
		Do("ship", func(context.Context, struct{}) (struct{}, error) {
			return struct{}{}, errors.New("no courier")
		}),
	)

	err := Run(context.Background(), flow, struct{}{})

	if errors.Is(err, ErrorCompensation) {
		t.Fatalf("compensation failed: %v", err)
	}

	if got != "ch_1" {
		t.Fatalf("got %q, want %q", got, "ch_1")
	}
}

func TestNilIntoStructInputIsRejected(t *testing.T) {
	err := Run[any](context.Background(), passTask("reserve"), nil)

	if err == nil || !strings.Contains(err.Error(), "input type mismatch") {
		t.Fatalf("expected input type mismatch, got %v", err)
	}
}

func TestCompensationErrorMessage(t *testing.T) {
	err := ErrorCompensationActionFunc("reserve", errors.New("warehouse offline"))

	if want := "compensation error for reserve: warehouse offline"; err.Error() != want {
		t.Fatalf("got %q, want %q", err.Error(), want)
	}
}
