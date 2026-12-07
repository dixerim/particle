package particle

import (
	"testing"
	"testing/fstest"
)

const benchmarkSource = `
test = module("test");
value = test.Value();
items = [1, 2, 3];
mapping = {"a": 1, "b": 2};

for item in items {
    value = value + item;
}

handler = func(input) {
    result = input + value;
};
`

type benchmarkModule struct{}

func (benchmarkModule) Name() string {
	return "test"
}

func (benchmarkModule) Lookup(name string) (any, bool) {
	if name != "Value" {
		return nil, false
	}

	return HostFunc(func(args ...any) ([]any, error) {
		return []any{int64(1)}, nil
	}), true
}

type benchmarkCallbackHost struct {
	callback Callable
}

func (h *benchmarkCallbackHost) Name() string {
	return "test"
}

func (h *benchmarkCallbackHost) Lookup(name string) (any, bool) {
	switch name {
	case "Register":
		return HostFunc(func(args ...any) ([]any, error) {
			values := Args(args)
			if err := values.Expect(1); err != nil {
				return nil, err
			}

			callback, err := values.Callable(0)
			if err != nil {
				return nil, err
			}

			h.callback = callback

			return nil, nil
		}), true
	default:
		return nil, false
	}
}

func benchmarkFS() fstest.MapFS {
	return fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(benchmarkSource)},
	}
}

func BenchmarkCompile(b *testing.B) {
	fSys := benchmarkFS()

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		compiler := NewCompiler()
		if err := compiler.RegisterModule(benchmarkModule{}); err != nil {
			b.Fatal(err)
		}

		if _, err := compiler.Compile(fSys, "main.ptc"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkConfigure(b *testing.B) {
	fSys := benchmarkFS()

	compiler := NewCompiler()
	if err := compiler.RegisterModule(benchmarkModule{}); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		b.StopTimer()

		program, err := compiler.Compile(fSys, "main.ptc")
		if err != nil {
			b.Fatal(err)
		}

		b.StartTimer()

		if err = program.Configure(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCallback(b *testing.B) {
	host := &benchmarkCallbackHost{}
	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(`
test = module("test");
test.Register(func(value) {
    result = value + 1;
    items = [result, result];
    items[0] + items[1];
});
`)},
	}

	compiler := NewCompiler()
	if err := compiler.RegisterModule(host); err != nil {
		b.Fatal(err)
	}

	program, err := compiler.Compile(fSys, "main.ptc")
	if err != nil {
		b.Fatal(err)
	}

	if err = program.Configure(); err != nil {
		b.Fatal(err)
	}

	if host.callback == nil {
		b.Fatal("expected registered callback")
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if _, err = host.callback.Call(int64(i)); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkHostFuncVoid(b *testing.B) {
	callable := HostFunc(func(args ...any) ([]any, error) {
		return nil, nil
	})

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if _, err := callable.Call(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkHostFunc(b *testing.B) {
	callable := HostFunc(func(args ...any) ([]any, error) {
		return args, nil
	})

	value := NewMap(map[string]any{
		"array": NewArray([]any{int64(1), "two"}),
		"text":  "value",
	})

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if _, err := callable.Call(value); err != nil {
			b.Fatal(err)
		}
	}
}
