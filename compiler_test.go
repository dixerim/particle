package particle

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

type testModule string

func (m testModule) Name() string {
	return string(m)
}

func (m testModule) Lookup(name string) (any, bool) {
	return nil, false
}

func TestCompilerCompile(t *testing.T) {
	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(`
import "./config.ptc" as config;
main = module("test");
`)},
		"config.ptc": &fstest.MapFile{Data: []byte(`
value = module("test");
`)},
	}

	compiler := NewCompiler(fSys, "main.ptc")
	if err := compiler.RegisterModule(testModule("test")); err != nil {
		t.Fatal(err)
	}

	program, err := compiler.Compile()
	if err != nil {
		t.Fatal(err)
	}

	if len(program.files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(program.files))
	}
}

func TestCompilerUnknownModule(t *testing.T) {
	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(`main = module("missing");`)},
	}

	_, err := NewCompiler(fSys, "main.ptc").Compile()
	if err == nil || !strings.Contains(err.Error(), "is not registered") {
		t.Fatalf("expected unregistered module error, got %v", err)
	}
}

func TestCompilerModuleMustBeLiteral(t *testing.T) {
	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(`
name = "test";
main = module(name);
`)},
	}

	compiler := NewCompiler(fSys, "main.ptc")
	if err := compiler.RegisterModule(testModule("test")); err != nil {
		t.Fatal(err)
	}

	_, err := compiler.Compile()
	if err == nil || !strings.Contains(err.Error(), "string literal") {
		t.Fatalf("expected string literal error, got %v", err)
	}
}

func TestCompilerReservedNamesCannotBeShadowed(t *testing.T) {
	tests := []struct {
		name  string
		files fstest.MapFS
		want  string
	}{
		{
			name: "module assignment",
			files: fstest.MapFS{
				"main.ptc": &fstest.MapFile{Data: []byte(`module = 1;`)},
			},
			want: "cannot shadow module",
		},
		{
			name: "exit assignment",
			files: fstest.MapFS{
				"main.ptc": &fstest.MapFile{Data: []byte(`exit = 1;`)},
			},
			want: "cannot shadow exit",
		},
		{
			name: "module func parameter",
			files: fstest.MapFS{
				"main.ptc": &fstest.MapFile{Data: []byte(`main = func(module) { return; };`)},
			},
			want: "cannot shadow module",
		},
		{
			name: "exit func parameter",
			files: fstest.MapFS{
				"main.ptc": &fstest.MapFile{Data: []byte(`main = func(exit) { return; };`)},
			},
			want: "cannot shadow exit",
		},
		{
			name: "module for binding",
			files: fstest.MapFS{
				"main.ptc": &fstest.MapFile{Data: []byte(`for module in [] { break; }`)},
			},
			want: "cannot shadow module",
		},
		{
			name: "exit for binding",
			files: fstest.MapFS{
				"main.ptc": &fstest.MapFile{Data: []byte(`for exit in [] { break; }`)},
			},
			want: "cannot shadow exit",
		},
		{
			name: "module import alias",
			files: fstest.MapFS{
				"main.ptc": &fstest.MapFile{Data: []byte(`import "./inc.ptc" as module;`)},
				"inc.ptc":  &fstest.MapFile{Data: []byte(`Value = 1;`)},
			},
			want: "cannot shadow module",
		},
		{
			name: "exit import alias",
			files: fstest.MapFS{
				"main.ptc": &fstest.MapFile{Data: []byte(`import "./inc.ptc" as exit;`)},
				"inc.ptc":  &fstest.MapFile{Data: []byte(`Value = 1;`)},
			},
			want: "cannot shadow exit",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewCompiler(test.files, "main.ptc").Compile()
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected %q, got %v", test.want, err)
			}
		})
	}
}

func TestCompilerImportCycle(t *testing.T) {
	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(`import "./a.ptc" as a;`)},
		"a.ptc":    &fstest.MapFile{Data: []byte(`import "./main.ptc" as main;`)},
	}

	_, err := NewCompiler(fSys, "main.ptc").Compile()
	if err == nil || !strings.Contains(err.Error(), "import cycle") {
		t.Fatalf("expected import cycle error, got %v", err)
	}
}

func TestCompilerE2EFixture(t *testing.T) {
	compiler := NewCompiler(os.DirFS("testdata/e2e"), "main.ptc")

	for _, name := range []string{"log", "http", "smpp", "strings", "json", "mysql", "postgres"} {
		if err := compiler.RegisterModule(testModule(name)); err != nil {
			t.Fatal(err)
		}
	}

	program, err := compiler.Compile()
	if err != nil {
		t.Fatal(err)
	}

	if len(program.files) != 3 {
		t.Fatalf("expected 3 files, got %d", len(program.files))
	}
}

func TestCompilerRegisterModules(t *testing.T) {
	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(`
first = module("first");
second = module("second");
`)},
	}

	compiler := NewCompiler(fSys, "main.ptc")
	if err := compiler.RegisterModules(testModule("first"), testModule("second")); err != nil {
		t.Fatal(err)
	}

	if _, err := compiler.Compile(); err != nil {
		t.Fatal(err)
	}
}

func TestCompilerRegisterModuleDuplicate(t *testing.T) {
	compiler := NewCompiler(fstest.MapFS{}, "main.ptc")

	if err := compiler.RegisterModule(testModule("test")); err != nil {
		t.Fatal(err)
	}

	if err := compiler.RegisterModule(testModule("test")); err == nil {
		t.Fatal("expected duplicate module error")
	}

	compiler = NewCompiler(fstest.MapFS{}, "main.ptc")

	if err := compiler.RegisterModules(testModule("test"), testModule("test")); err == nil {
		t.Fatal("expected duplicate module error from batch registration")
	}
}

func TestCompilerStringLiterals(t *testing.T) {
	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte("text = \"line\\nnext\";\nraw = `line\nnext`;\n")},
	}

	if _, err := NewCompiler(fSys, "main.ptc").Compile(); err != nil {
		t.Fatal(err)
	}
}

func TestCompilerControlFlow(t *testing.T) {
	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(`
if true {
	value = null;
} else if false {
	value = 1;
} else {
	value = 2;
}

for key, value in {"a": 1} {
	if value != null {
		continue;
	}

	break;
}
`)},
	}

	if _, err := NewCompiler(fSys, "main.ptc").Compile(); err != nil {
		t.Fatal(err)
	}
}

func TestCompilerModuleArgumentMustBeLiteral(t *testing.T) {
	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(`main = module("te" + "st");`)},
	}

	_, err := NewCompiler(fSys, "main.ptc").Compile()
	if err == nil || !strings.Contains(err.Error(), "string literal") {
		t.Fatalf("expected string literal error, got %v", err)
	}
}

func TestCompilerSyntaxCoverage(t *testing.T) {
	compiler := NewCompiler(os.DirFS("testdata"), "syntax.ptc")

	if err := compiler.RegisterModule(testModule("test")); err != nil {
		t.Fatal(err)
	}

	program, err := compiler.Compile()
	if err != nil {
		t.Fatal(err)
	}

	if len(program.files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(program.files))
	}
}

func TestCompilerInvalidModuleCalls(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{"no arguments", `main = module();`},
		{"too many arguments", `main = module("test", "other");`},
		{"bare module", `main = module;`},
		{"binary expression", `main = module("te" + "st");`},
		{"inside callback", `main = func() { value = module("missing"); };`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fSys := fstest.MapFS{
				"main.ptc": &fstest.MapFile{Data: []byte(test.source)},
			}

			compiler := NewCompiler(fSys, "main.ptc")
			if err := compiler.RegisterModule(testModule("test")); err != nil {
				t.Fatal(err)
			}

			if _, err := compiler.Compile(); err == nil {
				t.Fatal("expected compile error")
			}
		})
	}
}

func TestCompilerRejectsUnsupportedSyntax(t *testing.T) {
	tests := []string{
		`main = 1 * 2;`,
		`main = 1 - 2;`,
		`main = 1 / 2;`,
		`main = 1 < 2;`,
		`main = "bad\q";`,
		`main = "unterminated;`,
	}

	for _, source := range tests {
		fSys := fstest.MapFS{
			"main.ptc": &fstest.MapFile{Data: []byte(source)},
		}

		if _, err := NewCompiler(fSys, "main.ptc").Compile(); err == nil {
			t.Fatalf("expected error for %q", source)
		}
	}
}

func TestCompilerControlFlowErrors(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{"exit in callback", `main = func() { exit(); };`, "exit is not available in callbacks"},
		{"exit with argument", `exit(1);`, "exit takes no arguments"},
		{"exit as value", `main = exit;`, "exit must be called directly"},
		{"return outside callback", `return;`, "return outside callback"},
		{"break outside loop", `break;`, "break outside loop"},
		{"continue outside loop", `continue;`, "continue outside loop"},
		{"break in callback", `main = func() { break; };`, "break outside loop"},
		{"continue in nested callback", `for value in [] { main = func() { continue; }; }`, "continue outside loop"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fSys := fstest.MapFS{
				"main.ptc": &fstest.MapFile{Data: []byte(test.source)},
			}

			_, err := NewCompiler(fSys, "main.ptc").Compile()
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected %q, got %v", test.want, err)
			}
		})
	}
}
