package saga

import (
	"errors"
	"fmt"
)

var (
	ErrorRootEmpty = errors.New("root is empty")
	ErrorNoneKind  = errors.New("unsupported node kind")
	ErrorNoneMode  = errors.New("unsupported node mode")

	ErrorNodeNoExecuteFunc = func(name string) error { return fmt.Errorf("step %q has no execute function", name) }
	ErrorNodeExecutedFunc  = func(name string, err error) error { return &StepError{Step: name, Err: err} }
)

// StepError reports a task whose function returned an error.
type StepError struct {
	Step string
	Err  error
}

func (e *StepError) Error() string {
	return fmt.Sprintf("step %q failed: %v", e.Step, e.Err)
}

func (e *StepError) Unwrap() error {
	return e.Err
}

var (
	ErrorSequenceType = errors.New("sequence error")
	ErrorParallelType = errors.New("parallel error")
)

var (
	ErrorCompensation = errors.New("compensation error")

	ErrorCompensationActionFunc = func(name string, err error) error { return &CompensationError{Step: name, Err: err} }
)

// CompensationError reports a compensating action that failed. It matches
// ErrorCompensation with errors.Is.
type CompensationError struct {
	Step string
	Err  error
}

func (e *CompensationError) Error() string {
	return fmt.Sprintf("%v for %s: %v", ErrorCompensation, e.Step, e.Err)
}

func (e *CompensationError) Unwrap() []error {
	return []error{ErrorCompensation, e.Err}
}

var (
	ErrorGroupEmpty           = errors.New("group has no children")
	ErrorNilChild             = errors.New("group has a nil child")
	ErrorCompensationNilFunc  = errors.New("compensation action is nil")
	ErrorGroupPolicy          = errors.New("timeout and retry apply to tasks only")
	ErrorRegistryNil          = errors.New("registry is nil")
	ErrorRegistryName         = errors.New("registry name is empty")
	ErrorRegistryNilFunc      = errors.New("registry function is nil")
	ErrorRegistryDuplicate    = errors.New("function already registered")
	ErrorRegistryNotFound     = errors.New("function not registered")
	ErrorRegistryTypeMismatch = errors.New("registered function type mismatch")
)

var ErrorCycle = errors.New("workflow contains a cycle")
