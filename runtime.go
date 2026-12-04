package particle

// Object is a native value with named members. Lookup returns Particle values.
// Lookup may be called concurrently from callback invocations, so shared state
// must be synchronized by the implementation.
type Object interface {
	Lookup(name string) (any, bool)
}

// MutableObject is a native value whose named members can be assigned.
// Set receives a Particle value and may be called concurrently.
type MutableObject interface {
	Object

	Set(name string, value any) error
}

// Module is a native module registered with a compiler. Lookup may be called
// during configuration and again from callbacks, including concurrent calls.
type Module interface {
	Object

	Name() string
}

// Callable is a native function or a Particle callback.
// Arguments and results are Particle values. A non-nil error aborts evaluation;
// native failures that the script may inspect are returned as error values.
// The same Callable may be invoked concurrently.
type Callable interface {
	Call(args ...any) ([]any, error)
}

// HostFunc adapts a Go function to a Callable. Arguments are converted to Go
// values before the call and results are converted back to Particle values.
// A non-nil returned error becomes the last Particle value. The wrapped
// function may be called concurrently.
type HostFunc func(args ...any) ([]any, error)

func (f HostFunc) Call(args ...any) ([]any, error) {
	hostArgs := make([]any, len(args))
	for i, arg := range args {
		hostArgs[i] = toGo(arg)
	}

	values, err := f(hostArgs...)

	result := make([]any, 0, len(values)+1)
	for _, value := range values {
		result = append(result, fromGo(value))
	}

	if err != nil {
		result = append(result, err)
	}

	return result, nil
}
