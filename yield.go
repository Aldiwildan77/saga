package saga

import (
	"context"
	"fmt"
	"reflect"
	"sync"
)

// Yielder is a context that stores values shared between the steps of a run.
// Run gives every step one; get it with ctx.(saga.Yielder).
type Yielder interface {
	context.Context
	Set(key, value any)
	Get(key any) (any, bool)
}

// YieldContext is the Yielder that Run creates.
type YieldContext struct {
	context.Context
	parent Yielder
	mu     sync.RWMutex
	values map[any]any
}

// yieldScope lets a derived context, such as one with a deadline, keep using
// the values of the Yielder it was derived from.
type yieldScope struct {
	context.Context
	values Yielder
}

func (s *yieldScope) Set(key, value any) {
	s.values.Set(key, value)
}

func (s *yieldScope) Get(key any) (any, bool) {
	return s.values.Get(key)
}

// NewYieldContext returns a Yielder that wraps ctx. When ctx is a Yielder,
// lookups fall back to it, but new values stay in the returned one.
func NewYieldContext(ctx context.Context) Yielder {
	if ctx == nil {
		ctx = context.Background()
	}

	if parent, ok := ctx.(Yielder); ok {
		return &YieldContext{
			Context: ctx,
			parent:  parent,
			values:  make(map[any]any),
		}
	}

	return &YieldContext{
		Context: ctx,
		values:  make(map[any]any),
	}
}

// Set is safe for concurrent use: parallel branches share one context.
func (c *YieldContext) Set(key, value any) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.values == nil {
		c.values = make(map[any]any)
	}
	c.values[key] = value
}

// Get returns the value stored under key, falling back to the parent Yielder.
func (c *YieldContext) Get(key any) (any, bool) {
	c.mu.RLock()
	value, ok := c.values[key]
	c.mu.RUnlock()

	if ok {
		return value, true
	}

	if c.parent != nil {
		return c.parent.Get(key)
	}

	return nil, false
}

// Yield stores value in ctx, keyed by its type. Yielding the same type again
// replaces the value. A nil ctx is ignored.
func Yield[I any](ctx Yielder, value I) {
	if ctx == nil {
		return
	}

	ctx.Set(reflect.TypeFor[I](), value)
}

// YieldValue returns the value of type O that Yield stored in ctx.
func YieldValue[O any](ctx Yielder) (O, error) {
	var zero O
	key := reflect.TypeFor[O]()

	if ctx == nil {
		return zero, fmt.Errorf("yield value of type %v not found", key)
	}

	value, ok := ctx.Get(key)
	if !ok {
		return zero, fmt.Errorf("yield value of type %v not found", key)
	}

	result, ok := cast[O](value)
	if !ok {
		return zero, fmt.Errorf("yield value type mismatch for %v", key)
	}

	return result, nil
}
