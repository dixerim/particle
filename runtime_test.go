package particle

import (
	"errors"
	"testing"
	"testing/fstest"
)

type runtimeModule struct {
	name    string
	members map[string]any
}

func (m runtimeModule) Name() string {
	return m.name
}

func (m runtimeModule) Lookup(name string) (any, bool) {
	value, ok := m.members[name]

	return value, ok
}

func TestModuleLookup(t *testing.T) {
	info := HostFunc(func(args ...any) ([]any, error) {
		return args, nil
	})

	module := runtimeModule{
		name: "log",
		members: map[string]any{
			"Info": info,
		},
	}

	if module.Name() != "log" {
		t.Fatalf("unexpected name %q", module.Name())
	}

	member, ok := module.Lookup("Info")
	if !ok {
		t.Fatal("expected Info member")
	}

	values, err := member.(Callable).Call("message")
	if err != nil {
		t.Fatal(err)
	}

	if len(values) != 1 || values[0] != "message" {
		t.Fatalf("unexpected call result: %#v", values)
	}

	if _, ok = module.Lookup("Missing"); ok {
		t.Fatal("expected missing member")
	}
}

func TestHostFuncBridgesArguments(t *testing.T) {
	fn := HostFunc(func(args ...any) ([]any, error) {
		mapping, ok := args[0].(map[string]any)
		if !ok {
			t.Fatalf("expected map[string]any, got %#v", args[0])
		}

		items, ok := mapping["items"].([]any)
		if !ok {
			t.Fatalf("expected []any, got %#v", mapping["items"])
		}

		return []any{items[0]}, nil
	})

	values, err := fn.Call(NewMap(map[string]any{
		"items": NewArray([]any{int64(1)}),
	}))
	if err != nil {
		t.Fatal(err)
	}

	if len(values) != 1 || values[0] != int64(1) {
		t.Fatalf("unexpected result: %#v", values)
	}
}

func TestHostFuncBridgesResults(t *testing.T) {
	fn := HostFunc(func(args ...any) ([]any, error) {
		return []any{
			map[string]any{"value": args[0]},
			[]string{"a", "b"},
		}, nil
	})

	values, err := fn.Call(int64(1))
	if err != nil {
		t.Fatal(err)
	}

	if len(values) != 2 {
		t.Fatalf("expected 2 values, got %#v", values)
	}

	mapping, ok := values[0].(*Map)
	if !ok || mapping.Get("value") != int64(1) {
		t.Fatalf("unexpected map result: %#v", values[0])
	}

	array, ok := values[1].(*Array)
	if !ok || array.Len() != 2 {
		t.Fatalf("unexpected array result: %#v", values[1])
	}
}

func TestHostFuncErrorAsLastValue(t *testing.T) {
	cause := errors.New("failed")

	fn := HostFunc(func(args ...any) ([]any, error) {
		return []any{"partial"}, cause
	})

	values, err := fn.Call()
	if err != nil {
		t.Fatal(err)
	}

	if len(values) != 2 || values[0] != "partial" {
		t.Fatalf("unexpected result: %#v", values)
	}

	value, ok := values[1].(error)
	if !ok || !errors.Is(value, cause) {
		t.Fatalf("expected error value, got %#v", values[1])
	}
}

func TestHostFuncPassesNativeObject(t *testing.T) {
	type native struct {
		Name string
	}

	object := &native{Name: "test"}

	fn := HostFunc(func(args ...any) ([]any, error) {
		if args[0] != object {
			t.Fatalf("expected the same native object, got %#v", args[0])
		}

		return args, nil
	})

	if _, err := fn.Call(object); err != nil {
		t.Fatal(err)
	}
}

func TestCompilerRegistersRuntimeModule(t *testing.T) {
	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(`
log = module("log");
log.Info("hello");
`)},
	}

	compiler := NewCompiler(fSys, "main.ptc")
	module := runtimeModule{
		name: "log",
		members: map[string]any{
			"Info": HostFunc(func(args ...any) ([]any, error) {
				return nil, nil
			}),
		},
	}

	if err := compiler.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	program, err := compiler.Compile()
	if err != nil {
		t.Fatal(err)
	}

	registered, ok := program.modules["log"]
	if !ok || registered.Name() != "log" {
		t.Fatalf("expected compiled program to retain the log module, got %#v", registered)
	}
}
