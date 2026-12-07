package particle

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

type argsObject struct{}

func (argsObject) Lookup(name string) (any, bool) {
	return nil, false
}

func TestArgsArity(t *testing.T) {
	args := Args{int64(1), "two"}

	if args.Len() != 2 {
		t.Fatalf("expected 2 arguments, got %d", args.Len())
	}

	if err := args.Expect(2); err != nil {
		t.Fatal(err)
	}

	if err := args.Expect(1); err == nil || !strings.Contains(err.Error(), "expects 1 arguments, got 2") {
		t.Fatalf("expected arity error, got %v", err)
	}

	if err := args.AtLeast(2); err != nil {
		t.Fatal(err)
	}

	if err := args.AtLeast(3); err == nil || !strings.Contains(err.Error(), "expects at least 3 arguments, got 2") {
		t.Fatalf("expected minimum arity error, got %v", err)
	}
}

func TestArgsGetters(t *testing.T) {
	callback := HostFunc(func(args ...any) ([]any, error) {
		return nil, nil
	})
	object := argsObject{}

	args := Args{
		"text",
		int64(7),
		1.5,
		true,
		[]any{int64(1), "two"},
		map[string]any{"key": int64(3)},
		callback,
		object,
		nil,
	}

	if value, err := args.String(0); err != nil || value != "text" {
		t.Fatalf("expected string, got %#v (%v)", value, err)
	}

	if value, err := args.Int(1); err != nil || value != int64(7) {
		t.Fatalf("expected int, got %#v (%v)", value, err)
	}

	if value, err := args.Float(2); err != nil || value != 1.5 {
		t.Fatalf("expected float, got %#v (%v)", value, err)
	}

	if value, err := args.Bool(3); err != nil || !value {
		t.Fatalf("expected bool, got %#v (%v)", value, err)
	}

	if value, err := args.Array(4); err != nil || !reflect.DeepEqual(value, []any{int64(1), "two"}) {
		t.Fatalf("expected array, got %#v (%v)", value, err)
	}

	if value, err := args.Map(5); err != nil || !reflect.DeepEqual(value, map[string]any{"key": int64(3)}) {
		t.Fatalf("expected map, got %#v (%v)", value, err)
	}

	if value, err := args.Callable(6); err != nil || value == nil {
		t.Fatalf("expected callable, got %#v (%v)", value, err)
	}

	if value, err := args.Object(7); err != nil || value != object {
		t.Fatalf("expected object, got %#v (%v)", value, err)
	}

	if value, err := args.Value(8); err != nil || value != nil {
		t.Fatalf("expected null, got %#v (%v)", value, err)
	}
}

func TestArgsErrors(t *testing.T) {
	args := Args{"text", int64(7)}

	tests := []struct {
		name string
		get  func() (any, error)
		want string
	}{
		{
			name: "missing",
			get:  func() (any, error) { return args.Value(2) },
			want: "argument 2 is missing",
		},
		{
			name: "string",
			get:  func() (any, error) { return args.String(1) },
			want: "argument 1: expected string, got int64",
		},
		{
			name: "int",
			get:  func() (any, error) { return args.Int(0) },
			want: "argument 0: expected int, got string",
		},
		{
			name: "float",
			get:  func() (any, error) { return args.Float(0) },
			want: "argument 0: expected float, got string",
		},
		{
			name: "bool",
			get:  func() (any, error) { return args.Bool(0) },
			want: "argument 0: expected bool, got string",
		},
		{
			name: "array",
			get:  func() (any, error) { return args.Array(0) },
			want: "argument 0: expected array, got string",
		},
		{
			name: "map",
			get:  func() (any, error) { return args.Map(0) },
			want: "argument 0: expected map, got string",
		},
		{
			name: "callable",
			get:  func() (any, error) { return args.Callable(0) },
			want: "argument 0: expected callable, got string",
		},
		{
			name: "object",
			get:  func() (any, error) { return args.Object(0) },
			want: "argument 0: expected object, got string",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := test.get()
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected %q, got %v", test.want, err)
			}
		})
	}
}

func TestArgsMissing(t *testing.T) {
	getters := []struct {
		name string
		get  func(Args) (any, error)
	}{
		{name: "string", get: func(a Args) (any, error) { return a.String(0) }},
		{name: "int", get: func(a Args) (any, error) { return a.Int(0) }},
		{name: "float", get: func(a Args) (any, error) { return a.Float(0) }},
		{name: "bool", get: func(a Args) (any, error) { return a.Bool(0) }},
		{name: "array", get: func(a Args) (any, error) { return a.Array(0) }},
		{name: "map", get: func(a Args) (any, error) { return a.Map(0) }},
		{name: "callable", get: func(a Args) (any, error) { return a.Callable(0) }},
		{name: "object", get: func(a Args) (any, error) { return a.Object(0) }},
	}

	for _, getter := range getters {
		t.Run(getter.name, func(t *testing.T) {
			_, err := getter.get(nil)
			if err == nil || !strings.Contains(err.Error(), "argument 0 is missing") {
				t.Fatalf("expected missing argument error, got %v", err)
			}
		})
	}
}

type argsModule struct{}

func (argsModule) Name() string {
	return "test"
}

func (argsModule) Lookup(name string) (any, bool) {
	switch name {
	case "String":
		return HostFunc(func(args ...any) ([]any, error) {
			values := Args(args)
			if err := values.Expect(1); err != nil {
				return nil, err
			}

			value, err := values.String(0)
			if err != nil {
				return nil, err
			}

			return []any{value}, nil
		}), true
	case "Value":
		return HostFunc(func(args ...any) ([]any, error) {
			return nil, errors.New("value failure")
		}), true
	case "Nested":
		return HostFunc(func(args ...any) ([]any, error) {
			return nil, ArgumentErrorf("config %q is invalid", "address")
		}), true
	case "Hard":
		return argsHardError{}, true
	default:
		return nil, false
	}
}

type argsHardError struct{}

func (argsHardError) Call(args ...any) ([]any, error) {
	return nil, errors.New("hard failure")
}

func TestModuleArgumentErrorAborts(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{
			name:   "arity",
			source: "test = module(\"test\");\ntest.String();\n",
			want:   "main.ptc:2:12: expects 1 arguments, got 0",
		},
		{
			name:   "type",
			source: "test = module(\"test\");\ntest.String(1);\n",
			want:   "main.ptc:2:12: argument 0: expected string, got int64",
		},
		{
			name:   "nested",
			source: "test = module(\"test\");\ntest.Nested();\n",
			want:   `main.ptc:2:12: config "address" is invalid`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program, err := compileTestProgram(t, sourceFS(test.source), "main.ptc", argsModule{})
			if err != nil {
				t.Fatal(err)
			}

			err = program.Configure()
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected %q, got %v", test.want, err)
			}
		})
	}
}

func TestModuleErrorValue(t *testing.T) {
	ev, err := evaluateSource(t, `
test = module("test");
value = test.Value();
`, argsModule{})
	if err != nil {
		t.Fatal(err)
	}

	value := variable(t, ev, "value")

	failure, ok := value.(error)
	if !ok || !strings.Contains(failure.Error(), "value failure") {
		t.Fatalf("expected error value, got %#v", value)
	}
}

func TestModuleHardErrorAborts(t *testing.T) {
	program, err := compileTestProgram(t, sourceFS(`
test = module("test");
test.Hard();
`), "main.ptc", argsModule{})
	if err != nil {
		t.Fatal(err)
	}

	err = program.Configure()
	if err == nil || !strings.Contains(err.Error(), "hard failure") {
		t.Fatalf("expected hard failure, got %v", err)
	}
}
