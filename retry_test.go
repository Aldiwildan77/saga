package saga

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"
)

func TestRetryUntilSuccess(t *testing.T) {
	calls := 0

	flow := Do("charge", func(context.Context, struct{}) (struct{}, error) {
		calls++
		if calls < 3 {
			return struct{}{}, errors.New("gateway busy")
		}

		return struct{}{}, nil
	}).Retry(RetryPolicy{MaxAttempts: 3})

	if err := Run(context.Background(), flow, struct{}{}); err != nil {
		t.Fatal(err)
	}

	if calls != 3 {
		t.Fatalf("got %d calls, want 3", calls)
	}
}

func TestRetryStopsAtMaxAttempts(t *testing.T) {
	failures := []error{
		errors.New("first"),
		errors.New("second"),
		errors.New("third"),
	}
	calls := 0

	flow := Do("charge", func(context.Context, struct{}) (struct{}, error) {
		calls++
		return struct{}{}, failures[calls-1]
	}).Retry(RetryPolicy{MaxAttempts: 3})

	err := Run(context.Background(), flow, struct{}{})

	if calls != 3 {
		t.Fatalf("got %d calls, want 3", calls)
	}

	var stepErr *StepError
	if !errors.As(err, &stepErr) || stepErr.Step != "charge" {
		t.Fatalf("expected step error for charge, got %v", err)
	}

	if !errors.Is(err, failures[2]) || errors.Is(err, failures[0]) {
		t.Fatalf("expected only the last attempt error, got %v", err)
	}
}

func TestRetryWaitsBetweenAttempts(t *testing.T) {
	calls := 0

	flow := Do("charge", func(context.Context, struct{}) (struct{}, error) {
		calls++
		if calls == 1 {
			return struct{}{}, errors.New("gateway busy")
		}

		return struct{}{}, nil
	}).Retry(RetryPolicy{MaxAttempts: 2, Delay: 30 * time.Millisecond})

	start := time.Now()
	if err := Run(context.Background(), flow, struct{}{}); err != nil {
		t.Fatal(err)
	}

	if elapsed := time.Since(start); elapsed < 30*time.Millisecond {
		t.Fatalf("got %v between attempts, want at least 30ms", elapsed)
	}
}

func TestRetryStopsWhenContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0

	flow := Do("charge", func(context.Context, struct{}) (struct{}, error) {
		calls++
		cancel()
		return struct{}{}, errors.New("gateway busy")
	}).Retry(RetryPolicy{MaxAttempts: 3, Delay: time.Hour})

	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, flow, struct{}{})
	}()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context cancellation, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("retry kept waiting after the context was cancelled")
	}

	if calls != 1 {
		t.Fatalf("got %d calls, want 1", calls)
	}
}

func TestRetryTimeoutAppliesPerAttempt(t *testing.T) {
	calls := 0

	flow := Do("charge", func(ctx context.Context, in struct{}) (struct{}, error) {
		calls++
		if calls == 1 {
			return waitForCancel(ctx, in)
		}

		return struct{}{}, nil
	}).Timeout(10 * time.Millisecond).Retry(RetryPolicy{MaxAttempts: 2})

	if err := Run(context.Background(), flow, struct{}{}); err != nil {
		t.Fatal(err)
	}

	if calls != 2 {
		t.Fatalf("got %d calls, want 2", calls)
	}
}

func TestRetryDelay(t *testing.T) {
	tests := []struct {
		name   string
		policy RetryPolicy
		retry  int
		want   time.Duration
	}{
		{"no delay", RetryPolicy{}, 3, 0},
		{"fixed first", RetryPolicy{Delay: 100 * time.Millisecond}, 0, 100 * time.Millisecond},
		{"fixed later", RetryPolicy{Delay: 100 * time.Millisecond}, 4, 100 * time.Millisecond},
		{"fixed capped", RetryPolicy{Delay: time.Second, MaxDelay: 100 * time.Millisecond}, 0, 100 * time.Millisecond},
		{"exponential first", RetryPolicy{Backoff: ExponentialBackoff, Delay: 100 * time.Millisecond}, 0, 100 * time.Millisecond},
		{"exponential third", RetryPolicy{Backoff: ExponentialBackoff, Delay: 100 * time.Millisecond}, 2, 400 * time.Millisecond},
		{"exponential capped", RetryPolicy{Backoff: ExponentialBackoff, Delay: 100 * time.Millisecond, MaxDelay: 250 * time.Millisecond}, 2, 250 * time.Millisecond},
		{"exponential overflow", RetryPolicy{Backoff: ExponentialBackoff, Delay: time.Second}, 100, math.MaxInt64},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.policy.delay(tt.retry); got != tt.want {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRetryJitterStaysBelowDelay(t *testing.T) {
	policy := RetryPolicy{Delay: 100 * time.Millisecond, Jitter: true}

	for range 100 {
		if got := policy.delay(0); got < 0 || got >= 100*time.Millisecond {
			t.Fatalf("got %v, want within [0, 100ms)", got)
		}
	}
}

func TestRetryIfStopsOnPermanentError(t *testing.T) {
	declined := errors.New("card declined")
	calls := 0
	var seen error

	flow := Do("charge", func(context.Context, struct{}) (struct{}, error) {
		calls++
		return struct{}{}, declined
	}).Retry(RetryPolicy{
		MaxAttempts: 3,
		RetryIf: func(err error) bool {
			seen = err
			return !errors.Is(err, declined)
		},
	})

	err := Run(context.Background(), flow, struct{}{})

	if calls != 1 {
		t.Fatalf("got %d calls, want 1", calls)
	}

	if seen != declined {
		t.Fatalf("filter got %v, want the attempt error %v", seen, declined)
	}

	if !errors.Is(err, declined) {
		t.Fatalf("expected declined error, got %v", err)
	}
}

func TestRetryIfRetriesMatchingErrors(t *testing.T) {
	busy := errors.New("gateway busy")
	calls := 0

	flow := Do("charge", func(context.Context, struct{}) (struct{}, error) {
		calls++
		if calls < 3 {
			return struct{}{}, busy
		}

		return struct{}{}, nil
	}).Retry(RetryPolicy{
		MaxAttempts: 3,
		RetryIf:     func(err error) bool { return errors.Is(err, busy) },
	})

	if err := Run(context.Background(), flow, struct{}{}); err != nil {
		t.Fatal(err)
	}

	if calls != 3 {
		t.Fatalf("got %d calls, want 3", calls)
	}
}
