package saga

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"time"
)

// Backoff sets how the wait between retries grows.
type Backoff uint8

const (
	FixedBackoff Backoff = iota
	ExponentialBackoff
)

// RetryPolicy controls how a failed task runs again. The zero value runs the
// task once.
type RetryPolicy struct {
	// MaxAttempts counts every attempt, including the first.
	MaxAttempts int
	Backoff     Backoff
	// Delay is the wait before the first retry. Zero retries at once.
	Delay time.Duration
	// MaxDelay caps each wait. Zero means no cap.
	MaxDelay time.Duration
	// Jitter picks each wait at random between zero and the computed delay.
	Jitter bool
	// RetryIf reports whether the error of an attempt is worth retrying. Nil
	// retries every error.
	RetryIf func(error) bool
}

// Retry runs a failed task again under policy. Retries stop when the workflow
// context is cancelled.
func (n *Node[I, O]) Retry(policy RetryPolicy) *Node[I, O] {
	clone := n.clone()
	clone.retry = policy
	return clone
}

func (n *Node[I, O]) executeWithRetry(ctx context.Context, input I) (O, error) {
	for retried := 0; ; retried++ {
		output, err := n.attempt(ctx, input)
		if err == nil || retried+1 >= n.retry.MaxAttempts || !n.retry.retries(err) {
			return output, err
		}

		if waitErr := wait(ctx, n.retry.delay(retried)); waitErr != nil {
			return output, errors.Join(err, waitErr)
		}
	}
}

func (p RetryPolicy) retries(err error) bool {
	return p.RetryIf == nil || p.RetryIf(err)
}

func (p RetryPolicy) delay(retried int) time.Duration {
	limit := time.Duration(math.MaxInt64)
	if p.MaxDelay > 0 {
		limit = p.MaxDelay
	}

	d := min(max(p.Delay, 0), limit)

	if p.Backoff == ExponentialBackoff {
		for range retried {
			if d > limit/2 {
				d = limit
				break
			}

			d *= 2
		}
	}

	if p.Jitter && d > 0 {
		d = rand.N(d)
	}

	return d
}

func wait(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}

	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
