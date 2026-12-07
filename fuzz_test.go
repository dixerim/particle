package particle

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"
	"time"
)

type fuzzModule struct{}

func (fuzzModule) Name() string {
	return "test"
}

func (fuzzModule) Lookup(name string) (any, bool) {
	switch name {
	case "Value":
		return HostFunc(func(args ...any) ([]any, error) {
			return []any{int64(1)}, nil
		}), true
	case "Echo":
		return HostFunc(func(args ...any) ([]any, error) {
			return args, nil
		}), true
	case "Pair":
		return HostFunc(func(args ...any) ([]any, error) {
			return []any{int64(1), int64(2)}, nil
		}), true
	case "Fail":
		return HostFunc(func(args ...any) ([]any, error) {
			return nil, errors.New("fuzz failure")
		}), true
	default:
		return nil, false
	}
}

func compileFuzzProgram(source []byte) *Program {
	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: source},
		"lib.ptc":  &fstest.MapFile{Data: []byte("Value = 1;\n")},
	}

	compiler := NewCompiler()
	if err := compiler.RegisterModule(fuzzModule{}); err != nil {
		return nil
	}

	program, err := compiler.Compile(fSys, "main.ptc")
	if err != nil {
		return nil
	}

	return program
}

func FuzzCompile(f *testing.F) {
	f.Add([]byte("value = 1;\n"))
	f.Add([]byte("value = -1 + 2 * 3;\n"))
	f.Add([]byte("values = [1, 2, 3,];\n"))
	f.Add([]byte("config = {\"a\": 1, \"b\": 2,};\n"))
	f.Add([]byte("for key, value in {\"a\": 1} { break; }\n"))
	f.Add([]byte("handler = func(request, response) { return; };\n"))
	f.Add([]byte("import \"./lib.ptc\" as lib;\nvalue = lib.Value;\n"))
	f.Add([]byte("value = ;\n"))

	f.Fuzz(func(t *testing.T, source []byte) {
		_ = compileFuzzProgram(source)
	})
}

func FuzzConfigure(f *testing.F) {
	f.Add([]byte("value = 1;\n"))
	f.Add([]byte("test = module(\"test\");\nvalue = test.Value();\n"))
	f.Add([]byte("test = module(\"test\");\nvalue = test.Echo(1, \"two\");\n"))
	f.Add([]byte("test = module(\"test\");\nvalue = test.Pair();\n"))
	f.Add([]byte("test = module(\"test\");\nif test.Fail() { value = 1; }\n"))
	f.Add([]byte("test = module(\"test\");\nhandler = func(value) { test.Echo(value); };\n"))
	f.Add([]byte("import \"./lib.ptc\" as lib;\nvalue = lib.Value;\n"))

	f.Fuzz(func(t *testing.T, source []byte) {
		program := compileFuzzProgram(source)
		if program == nil {
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()

		_ = program.ConfigureContext(ctx)
	})
}
