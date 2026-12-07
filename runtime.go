package particle

import (
	"context"
	"errors"
)

// Object is a native value with named members. Lookup returns Particle values.
// Lookup may be called concurrently from callback invocations, so shared state
// must be synchronized by the implementation.
type Object interface {
	// Lookup returns the member value for name. The bool result reports
	// whether the member exists.
	Lookup(name string) (any, bool)
}

// MutableObject is a native value whose named members can be assigned.
// Set receives a Particle value and may be called concurrently.
type MutableObject interface {
	Object

	// Set assigns value to the member name.
	Set(name string, value any) error
}

// Module is a native module registered with a compiler. Lookup may be called
// during configuration and again from callbacks, including concurrent calls.
// Module code is host code: the language does not recover panics from it.
type Module interface {
	Object

	// Name returns the name used by the module("name") built-in.
	Name() string
}

// Callable is a native function or a Particle callback.
// Arguments and results are Particle values. A non-nil error aborts evaluation;
// native failures that the script may inspect are returned as error values.
// The same Callable may be invoked concurrently. Panics are not recovered.
type Callable interface {
	// Call invokes the callable with Particle arguments and returns Particle
	// results. A non-nil error aborts evaluation.
	Call(args ...any) ([]any, error)
}

// ContextCallable is a Callable that can use a context. The evaluator prefers
// CallContext when a Callable implements this interface.
type ContextCallable interface {
	Callable

	// CallContext invokes the callable with ctx. A nil ctx is treated as
	// context.Background().
	CallContext(ctx context.Context, args ...any) ([]any, error)
}

type hostCallable interface {
	callHost(ctx context.Context, args []any) ([]any, error)
}

func invokeHost(ctx context.Context, callable hostCallable, args []any) ([]any, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	hostArgs := make([]any, len(args))
	for i, arg := range args {
		hostArgs[i] = toGo(arg)
	}

	values, err := callable.callHost(ctx, hostArgs)

	if err != nil {
		if _, ok := errors.AsType[*argumentError](err); ok {
			return nil, err
		}
	}

	if len(values) == 0 && err == nil {
		return nil, nil
	}

	result := make([]any, 0, len(values)+1)
	for _, value := range values {
		result = append(result, fromGo(value))
	}

	if err != nil {
		result = append(result, err)
	}

	return result, nil
}

// HostFunc adapts a Go function to a Callable. Arguments are converted to Go
// values before the call and results are converted back to Particle values.
// A non-nil returned error becomes the last Particle value, except for
// argument errors created by Args or ArgumentErrorf, which abort evaluation.
// The wrapped function may be called concurrently, and panics from it are not
// recovered. Use Args to check arity and argument types without panicking.
type HostFunc func(args ...any) ([]any, error)

func (f HostFunc) callHost(_ context.Context, args []any) ([]any, error) {
	return f(args...)
}

// Call implements Callable.
func (f HostFunc) Call(args ...any) ([]any, error) {
	return invokeHost(context.Background(), f, args)
}

// HostFuncContext adapts a context-aware Go function to a ContextCallable.
// Conversions and error handling are the same as for HostFunc.
type HostFuncContext func(ctx context.Context, args ...any) ([]any, error)

func (f HostFuncContext) callHost(ctx context.Context, args []any) ([]any, error) {
	return f(ctx, args...)
}

// Call invokes the function with a background context.
func (f HostFuncContext) Call(args ...any) ([]any, error) {
	return f.CallContext(context.Background(), args...)
}

// CallContext invokes the function with ctx. A nil ctx is treated as
// context.Background().
func (f HostFuncContext) CallContext(ctx context.Context, args ...any) ([]any, error) {
	return invokeHost(ctx, f, args)
}

var (
	_ Callable        = HostFunc(nil)
	_ ContextCallable = HostFuncContext(nil)
)

// CallWithContext invokes callable with ctx when it implements
// ContextCallable. Otherwise it falls back to Callable.Call and the context is
// not propagated. A nil ctx is treated as context.Background().
func CallWithContext(ctx context.Context, callable Callable, args ...any) ([]any, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	if contextual, ok := callable.(ContextCallable); ok {
		return contextual.CallContext(ctx, args...)
	}

	return callable.Call(args...)
}
