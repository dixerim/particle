package particle

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestCompileDiagnosticPositions(t *testing.T) {
	tests := []struct {
		name string
		main string
		lib  string
		want string
	}{
		{
			name: "parser",
			main: "value = ;\n",
			want: `main.ptc:1:9: unexpected token ";"`,
		},
		{
			name: "lexer",
			main: "value = \"unterminated;\n",
			want: "main.ptc:1:9: lexer: invalid input text",
		},
		{
			name: "import path",
			main: "import \"bad.ptc\" as lib;\n",
			want: `main.ptc:1:1: import "bad.ptc" must start with "./" or "../"`,
		},
		{
			name: "undefined name",
			main: "value = missing;\n",
			want: `main.ptc:1:9: undefined name "missing"`,
		},
		{
			name: "used before assignment",
			main: "value = other;\nother = 1;\n",
			want: `main.ptc:1:9: "other" is used before assignment`,
		},
		{
			name: "break outside loop",
			main: "break;\n",
			want: "main.ptc:1:1: break outside loop",
		},
		{
			name: "module shadow",
			main: "for module in [] { break; }\n",
			want: "main.ptc:1:1: cannot shadow module",
		},
		{
			name: "module not registered",
			main: "x = module(\"missing\");\n",
			want: `main.ptc:1:12: module "missing" is not registered`,
		},
		{
			name: "private import",
			main: "import \"./lib.ptc\" as lib;\n\nvalue = lib.private;\n",
			lib:  "private = 1;\n",
			want: "main.ptc:3:12: lib.private is private",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fSys := fstest.MapFS{
				"main.ptc": &fstest.MapFile{Data: []byte(test.main)},
			}

			if test.lib != "" {
				fSys["lib.ptc"] = &fstest.MapFile{Data: []byte(test.lib)}
			}

			_, err := NewCompiler().Compile(fSys, "main.ptc")
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected %q, got %v", test.want, err)
			}
		})
	}
}

func TestRuntimeDiagnosticPositions(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{
			name:   "binary",
			source: "x = 1;\nx = x + \"a\";\n",
			want:   "main.ptc:2:7: cannot add int64 and string",
		},
		{
			name:   "index",
			source: "items = [1];\nitems[5] = 2;\n",
			want:   "main.ptc:2:6: array index 5 is out of range",
		},
		{
			name:   "member",
			source: "x = 1;\nvalue = x.Field;\n",
			want:   `main.ptc:2:10: cannot access member "Field" on int64`,
		},
		{
			name:   "iterate",
			source: "for item in 1 {}\n",
			want:   "main.ptc:1:1: cannot iterate over int64",
		},
		{
			name:   "condition",
			source: "if 1 + \"a\" {}\n",
			want:   "main.ptc:1:6: cannot add int64 and string",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program, err := compileTestProgram(t, sourceFS(test.source), "main.ptc")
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

func TestImportRuntimeDiagnosticPosition(t *testing.T) {
	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte("import \"./lib.ptc\" as lib;\n")},
		"lib.ptc":  &fstest.MapFile{Data: []byte("x = 1 + \"a\";\n")},
	}

	program, err := compileTestProgram(t, fSys, "main.ptc")
	if err != nil {
		t.Fatal(err)
	}

	err = program.Configure()
	want := `main.ptc:1:1: import "./lib.ptc": lib.ptc:1:7: cannot add int64 and string`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("expected %q, got %v", want, err)
	}
}

func TestCallbackDiagnosticPositions(t *testing.T) {
	host := newEvaluatorHost()

	configureSource(t, `
test = module("test");
test.Register(func() {
    value = 1 + "a";
});
test.Register(func(first) {
    return;
});
`, host)

	_, err := closureAt(t, host, 0).Call()
	want := "main.ptc:4:15: cannot add int64 and string"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("expected %q, got %v", want, err)
	}

	_, err = closureAt(t, host, 1).Call()
	want = "main.ptc:6:15: callback expects 1 arguments, got 0"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("expected %q, got %v", want, err)
	}
}

func TestReturnDiagnosticPosition(t *testing.T) {
	host := newEvaluatorHost()

	configureSource(t, `
test = module("test");
test.Register(func() {
    err = test.FailOnly();
    if err {
        return err;
    }
});
`, host)

	_, err := closureAt(t, host, 0).Call()
	want := "main.ptc:6:9: host failure"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("expected %q, got %v", want, err)
	}
}
