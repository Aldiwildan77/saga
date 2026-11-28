package saga

import (
	"reflect"
	"sync"
)

// isNil also catches a typed nil, such as the *Node returned by a failed DoFrom.
func isNil(n nodeRunner) bool {
	if n == nil {
		return true
	}

	v := reflect.ValueOf(n)
	return v.Kind() == reflect.Pointer && v.IsNil()
}

// cast converts v to T. A type assertion on a nil interface always fails, so a
// nil v converts to the zero T when T can hold nil.
func cast[T any](v any) (T, bool) {
	if v == nil {
		var zero T
		return zero, canBeNil(reflect.TypeFor[T]())
	}

	t, ok := v.(T)
	return t, ok
}

func canBeNil(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Interface, reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan, reflect.UnsafePointer:
		return true
	default:
		return false
	}
}

// runConcurrently calls fn for every index in its own goroutine and waits for
// all of them. A panic in fn is raised again in the calling goroutine, so the
// caller of Run can recover it, as it can for a panic in a sequence.
func runConcurrently(n int, fn func(i int)) {
	var (
		wg         sync.WaitGroup
		once       sync.Once
		panicked   bool
		panicValue any
	)

	for i := range n {
		wg.Go(func() {
			defer func() {
				if r := recover(); r != nil {
					once.Do(func() { panicked, panicValue = true, r })
				}
			}()

			fn(i)
		})
	}

	wg.Wait()

	if panicked {
		panic(panicValue)
	}
}
