package particle

import (
	"strings"
	"testing"
	"testing/fstest"
)

func compileFS(t *testing.T, fSys fstest.MapFS, entry string) error {
	t.Helper()

	_, err := NewCompiler().Compile(fSys, entry)

	return err
}

func TestCompilerImportPaths(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{
			name:   "missing file",
			source: `import "./missing.ptc" as missing;`,
			want:   "missing.ptc",
		},
		{
			name:   "bare path",
			source: `import "lib.ptc" as lib;`,
			want:   "must start with",
		},
		{
			name:   "absolute path",
			source: `import "/lib.ptc" as lib;`,
			want:   "must start with",
		},
		{
			name:   "wrong extension",
			source: `import "./lib.txt" as lib;`,
			want:   "must end with .ptc",
		},
		{
			name:   "uppercase extension",
			source: `import "./lib.PTC" as lib;`,
			want:   "must end with .ptc",
		},
		{
			name:   "no extension",
			source: `import "./lib" as lib;`,
			want:   "must end with .ptc",
		},
		{
			name:   "escaping path",
			source: `import "../lib.ptc" as lib;`,
			want:   "escapes the filesystem root",
		},
		{
			name:   "cleaned escaping path",
			source: `import "./../lib.ptc" as lib;`,
			want:   "escapes the filesystem root",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fSys := fstest.MapFS{
				"main.ptc": &fstest.MapFile{Data: []byte(test.source)},
			}

			err := compileFS(t, fSys, "main.ptc")
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected %q, got %v", test.want, err)
			}

			if !strings.Contains(err.Error(), "main.ptc") {
				t.Fatalf("expected importer in error, got %v", err)
			}
		})
	}
}

func TestCompilerImportDiagnostics(t *testing.T) {
	fSys := fstest.MapFS{
		"main.ptc":  &fstest.MapFile{Data: []byte(`import "./dir/a.ptc" as a;`)},
		"dir/a.ptc": &fstest.MapFile{Data: []byte(`import "./missing.ptc" as missing;`)},
	}

	err := compileFS(t, fSys, "main.ptc")
	if err == nil || !strings.Contains(err.Error(), "dir/a.ptc") ||
		!strings.Contains(err.Error(), "./missing.ptc") {
		t.Fatalf("expected nested import diagnostic, got %v", err)
	}
}

func TestCompilerImportRelativePaths(t *testing.T) {
	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(
			`import "./dir/../top.ptc" as top; value = top.Value;`,
		)},
		"dir/main.ptc": &fstest.MapFile{Data: []byte(
			`import "../top.ptc" as top; value = top.Value;`,
		)},
		"dir/sub/main.ptc": &fstest.MapFile{Data: []byte(
			`import "../../top.ptc" as top; value = top.Value;`,
		)},
		"top.ptc": &fstest.MapFile{Data: []byte(`Value = 1;`)},
	}

	for _, entry := range []string{"main.ptc", "dir/main.ptc", "dir/sub/main.ptc"} {
		if err := compileFS(t, fSys, entry); err != nil {
			t.Fatalf("%s: %v", entry, err)
		}
	}
}

func TestCompilerEntryPointValidation(t *testing.T) {
	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(`value = 1;`)},
		"main.txt": &fstest.MapFile{Data: []byte(`value = 1;`)},
	}

	tests := []struct {
		name  string
		entry string
		want  string
	}{
		{name: "valid", entry: "main.ptc"},
		{name: "cleaned valid", entry: "./main.ptc"},
		{name: "wrong extension", entry: "main.txt", want: "must end with .ptc"},
		{name: "missing file", entry: "missing.ptc", want: "missing.ptc"},
		{name: "escaping", entry: "../main.ptc", want: "invalid entry point"},
		{name: "absolute", entry: "/main.ptc", want: "invalid entry point"},
		{name: "empty", entry: "", want: "invalid entry point"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := compileFS(t, fSys, test.entry)
			if test.want == "" {
				if err != nil {
					t.Fatalf("expected success, got %v", err)
				}

				return
			}

			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected %q, got %v", test.want, err)
			}
		})
	}
}
