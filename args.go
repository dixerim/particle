package particle

import "fmt"

// Args is the argument list of a module method. HostFunc converts arguments
// to Go values before the call, so arrays arrive as []any and maps as
// map[string]any. The methods report argument errors instead of panicking.
// HostFunc treats those errors as hard evaluation errors.
type Args []any

type argumentError struct {
	err error
}

func (e *argumentError) Error() string {
	return e.err.Error()
}

func (e *argumentError) Unwrap() error {
	return e.err
}

// ArgumentErrorf creates an argument error for nested argument validation.
// HostFunc treats it as a hard evaluation error, like errors returned by Args
// methods.
func ArgumentErrorf(format string, args ...any) error {
	return newArgumentError(format, args...)
}

func newArgumentError(format string, args ...any) error {
	return &argumentError{err: fmt.Errorf(format, args...)}
}

// Len returns the number of arguments.
func (a Args) Len() int {
	return len(a)
}

// Expect reports an error unless there are exactly count arguments.
func (a Args) Expect(count int) error {
	if len(a) != count {
		return newArgumentError("expects %d arguments, got %d", count, len(a))
	}

	return nil
}

// AtLeast reports an error when there are fewer than count arguments.
func (a Args) AtLeast(count int) error {
	if len(a) < count {
		return newArgumentError("expects at least %d arguments, got %d", count, len(a))
	}

	return nil
}

func (a Args) at(index int) (any, error) {
	if index < 0 || index >= len(a) {
		return nil, newArgumentError("argument %d is missing", index)
	}

	return a[index], nil
}

func (a Args) expected(index int, kind string, value any) error {
	return newArgumentError("argument %d: expected %s, got %T", index, kind, value)
}

// Value returns the argument at index without converting its type.
func (a Args) Value(index int) (any, error) {
	return a.at(index)
}

// String returns the argument at index as a string.
func (a Args) String(index int) (string, error) {
	value, err := a.at(index)
	if err != nil {
		return "", err
	}

	result, ok := value.(string)
	if !ok {
		return "", a.expected(index, "string", value)
	}

	return result, nil
}

// Int returns the argument at index as an int64.
func (a Args) Int(index int) (int64, error) {
	value, err := a.at(index)
	if err != nil {
		return 0, err
	}

	result, ok := value.(int64)
	if !ok {
		return 0, a.expected(index, "int", value)
	}

	return result, nil
}

// Float returns the argument at index as a float64.
func (a Args) Float(index int) (float64, error) {
	value, err := a.at(index)
	if err != nil {
		return 0, err
	}

	result, ok := value.(float64)
	if !ok {
		return 0, a.expected(index, "float", value)
	}

	return result, nil
}

// Bool returns the argument at index as a bool.
func (a Args) Bool(index int) (bool, error) {
	value, err := a.at(index)
	if err != nil {
		return false, err
	}

	result, ok := value.(bool)
	if !ok {
		return false, a.expected(index, "bool", value)
	}

	return result, nil
}

// Array returns the argument at index as an array.
func (a Args) Array(index int) ([]any, error) {
	value, err := a.at(index)
	if err != nil {
		return nil, err
	}

	result, ok := value.([]any)
	if !ok {
		return nil, a.expected(index, "array", value)
	}

	return result, nil
}

// Map returns the argument at index as a map.
func (a Args) Map(index int) (map[string]any, error) {
	value, err := a.at(index)
	if err != nil {
		return nil, err
	}

	result, ok := value.(map[string]any)
	if !ok {
		return nil, a.expected(index, "map", value)
	}

	return result, nil
}

// Callable returns the argument at index as a callback.
func (a Args) Callable(index int) (Callable, error) {
	value, err := a.at(index)
	if err != nil {
		return nil, err
	}

	result, ok := value.(Callable)
	if !ok {
		return nil, a.expected(index, "callable", value)
	}

	return result, nil
}

// Object returns the argument at index as a native object.
func (a Args) Object(index int) (Object, error) {
	value, err := a.at(index)
	if err != nil {
		return nil, err
	}

	result, ok := value.(Object)
	if !ok {
		return nil, a.expected(index, "object", value)
	}

	return result, nil
}
