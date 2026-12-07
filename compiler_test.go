package particle

import (
	"os"
	"strings"
	"sync"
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

type configureRunner struct {
	program *Program
	results chan<- error
	wait    *sync.WaitGroup
}

func (r *configureRunner) run() {
	defer r.wait.Done()

	r.results <- r.program.Configure()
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

	compiler := NewCompiler()
	if err := compiler.RegisterModule(testModule("test")); err != nil {
		t.Fatal(err)
	}

	program, err := compiler.Compile(fSys, "main.ptc")
	if err != nil {
		t.Fatal(err)
	}

	if len(program.files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(program.files))
	}
}

func TestCompilerReusable(t *testing.T) {
	firstFS := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(`first = 1;`)},
	}
	secondFS := fstest.MapFS{
		"other.ptc": &fstest.MapFile{Data: []byte(`second = 2;`)},
	}

	compiler := NewCompiler()

	firstProgram, err := compiler.Compile(firstFS, "main.ptc")
	if err != nil {
		t.Fatal(err)
	}

	secondProgram, err := compiler.Compile(secondFS, "other.ptc")
	if err != nil {
		t.Fatal(err)
	}

	if len(firstProgram.files) != 1 {
		t.Fatalf("expected the first program to keep its own files, got %d", len(firstProgram.files))
	}

	if _, ok := firstProgram.files["other.ptc"]; ok {
		t.Fatal("expected a later compile not to modify an earlier program")
	}

	if len(secondProgram.files) != 1 {
		t.Fatalf("expected 1 file in the second program, got %d", len(secondProgram.files))
	}
}

func TestProgramConfigureOnce(t *testing.T) {
	program, err := compileTestProgram(t, sourceFS("value = 1;\n"), "main.ptc")
	if err != nil {
		t.Fatal(err)
	}

	if err = program.Configure(); err != nil {
		t.Fatal(err)
	}

	err = program.Configure()
	if err == nil || !strings.Contains(err.Error(), "program is already configured") {
		t.Fatalf("expected already configured error, got %v", err)
	}
}

func TestProgramConfigureConcurrent(t *testing.T) {
	program, err := compileTestProgram(t, sourceFS("value = 1;\n"), "main.ptc")
	if err != nil {
		t.Fatal(err)
	}

	results := make(chan error, 2)

	var wait sync.WaitGroup

	for range 2 {
		wait.Add(1)

		runner := &configureRunner{
			program: program,
			results: results,
			wait:    &wait,
		}

		go runner.run()
	}

	wait.Wait()
	close(results)

	var succeeded int

	for err = range results {
		if err == nil {
			succeeded++

			continue
		}

		if !strings.Contains(err.Error(), "program is already configured") {
			t.Fatalf("unexpected configure error: %v", err)
		}
	}

	if succeeded != 1 {
		t.Fatalf("expected exactly one successful configuration, got %d", succeeded)
	}
}

func TestCompilerUnknownModule(t *testing.T) {
	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(`main = module("missing");`)},
	}

	_, err := NewCompiler().Compile(fSys, "main.ptc")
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

	compiler := NewCompiler()
	if err := compiler.RegisterModule(testModule("test")); err != nil {
		t.Fatal(err)
	}

	_, err := compiler.Compile(fSys, "main.ptc")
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
			name: "module func parameter",
			files: fstest.MapFS{
				"main.ptc": &fstest.MapFile{Data: []byte(`main = func(module) { return; };`)},
			},
			want: "cannot shadow module",
		},
		{
			name: "module for binding",
			files: fstest.MapFS{
				"main.ptc": &fstest.MapFile{Data: []byte(`for module in [] { break; }`)},
			},
			want: "cannot shadow module",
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
			name: "module compound assignment",
			files: fstest.MapFS{
				"main.ptc": &fstest.MapFile{Data: []byte(`module += 1;`)},
			},
			want: "cannot shadow module",
		},
		{
			name: "module increment",
			files: fstest.MapFS{
				"main.ptc": &fstest.MapFile{Data: []byte(`module++;`)},
			},
			want: "cannot shadow module",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewCompiler().Compile(test.files, "main.ptc")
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

	_, err := NewCompiler().Compile(fSys, "main.ptc")
	if err == nil || !strings.Contains(err.Error(), "import cycle") {
		t.Fatalf("expected import cycle error, got %v", err)
	}
}

func TestCompilerE2EFixture(t *testing.T) {
	compiler := NewCompiler()

	for _, name := range []string{"log", "http", "smpp", "strings", "json", "mysql", "postgres"} {
		if err := compiler.RegisterModule(testModule(name)); err != nil {
			t.Fatal(err)
		}
	}

	program, err := compiler.Compile(os.DirFS("testdata/e2e"), "main.ptc")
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

	compiler := NewCompiler()
	if err := compiler.RegisterModules(testModule("first"), testModule("second")); err != nil {
		t.Fatal(err)
	}

	if _, err := compiler.Compile(fSys, "main.ptc"); err != nil {
		t.Fatal(err)
	}
}

func TestCompilerRegisterModuleDuplicate(t *testing.T) {
	compiler := NewCompiler()

	if err := compiler.RegisterModule(testModule("test")); err != nil {
		t.Fatal(err)
	}

	if err := compiler.RegisterModule(testModule("test")); err == nil {
		t.Fatal("expected duplicate module error")
	}

	compiler = NewCompiler()

	if err := compiler.RegisterModules(testModule("test"), testModule("test")); err == nil {
		t.Fatal("expected duplicate module error from batch registration")
	}
}

func TestCompilerStringLiterals(t *testing.T) {
	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte("text = \"line\\nnext\";\nraw = `line\nnext`;\n")},
	}

	if _, err := NewCompiler().Compile(fSys, "main.ptc"); err != nil {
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

	if _, err := NewCompiler().Compile(fSys, "main.ptc"); err != nil {
		t.Fatal(err)
	}
}

func TestCompilerModuleArgumentMustBeLiteral(t *testing.T) {
	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(`main = module("te" + "st");`)},
	}

	_, err := NewCompiler().Compile(fSys, "main.ptc")
	if err == nil || !strings.Contains(err.Error(), "string literal") {
		t.Fatalf("expected string literal error, got %v", err)
	}
}

func TestCompilerSyntaxCoverage(t *testing.T) {
	compiler := NewCompiler()

	if err := compiler.RegisterModule(testModule("test")); err != nil {
		t.Fatal(err)
	}

	program, err := compiler.Compile(os.DirFS("testdata"), "syntax.ptc")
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

			compiler := NewCompiler()
			if err := compiler.RegisterModule(testModule("test")); err != nil {
				t.Fatal(err)
			}

			if _, err := compiler.Compile(fSys, "main.ptc"); err == nil {
				t.Fatal("expected compile error")
			}
		})
	}
}

func TestCompilerRejectsUnsupportedSyntax(t *testing.T) {
	tests := []string{
		`main = 1 ** 2;`,
		`main = "bad\q";`,
		`main = "unterminated;`,
		`main = 1; other = main++;`,
		`main = 1; main++ + 1;`,
		`main = 1; ++main;`,
		`main = 1; main + other++;`,
		`main = 1; other = 2; main, other += 1;`,
		`main + other = 1;`,
		`1 = 2;`,
		`main = -;`,
	}

	for _, source := range tests {
		fSys := fstest.MapFS{
			"main.ptc": &fstest.MapFile{Data: []byte(source)},
		}

		if _, err := NewCompiler().Compile(fSys, "main.ptc"); err == nil {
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
		{"removed exit builtin", `exit();`, "undefined name"},
		{"return missing semicolon", `return null`, `expected ";"`},
		{"undefined return operand", `return missing;`, "undefined name"},
		{"unassigned return operand", `return value; value = null;`, "used before assignment"},
		{"unassigned callback return operand", `main = func() { return value; value = null; };`, "used before assignment"},
		{"break outside loop", `break;`, "break outside loop"},
		{"continue outside loop", `continue;`, "continue outside loop"},
		{"break in callback", `main = func() { break; };`, "break outside loop"},
		{"continue in nested callback", `for value in [] { main = func() { continue; }; }`, "continue outside loop"},
		{"undefined compound target", `value += 1;`, "undefined name"},
		{"unassigned compound target", `value += 1; value = 1;`, "used before assignment"},
		{"undefined increment target", `value++;`, "undefined name"},
		{"unassigned increment target", `value++; value = 1;`, "used before assignment"},
		{"undefined field increment target", `value.Field++;`, "undefined name"},
		{"undefined index compound target", `value[0] += 1;`, "undefined name"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fSys := fstest.MapFS{
				"main.ptc": &fstest.MapFile{Data: []byte(test.source)},
			}

			_, err := NewCompiler().Compile(fSys, "main.ptc")
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected %q, got %v", test.want, err)
			}
		})
	}
}
