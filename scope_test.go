package particle

import (
	"strings"
	"testing"
	"testing/fstest"
)

func compileSource(t *testing.T, source string) error {
	t.Helper()

	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(source)},
	}

	_, err := NewCompiler(fSys, "main.ptc").Compile()

	return err
}

func TestScopeNames(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{
			name:   "undefined",
			source: `value = missing;`,
			want:   "undefined name",
		},
		{
			name:   "undefined in callback",
			source: `main = func() { value = missing; };`,
			want:   "undefined name",
		},
		{
			name:   "parameter",
			source: `main = func(param) { value = param; };`,
		},
		{
			name:   "local",
			source: `main = func() { value = 1; result = value; };`,
		},
		{
			name:   "read before local assignment",
			source: `main = func() { result = value; value = 1; };`,
			want:   "used before assignment",
		},
		{
			name:   "top-level read before assignment",
			source: `value = later; later = 1;`,
			want:   "used before assignment",
		},
		{
			name:   "top-level after assignment",
			source: `value = 1; result = value;`,
		},
		{
			name:   "if both branches",
			source: `if true { value = 1; } else { value = 2; } result = value;`,
		},
		{
			name:   "if one branch",
			source: `if true { value = 1; } result = value;`,
			want:   "used before assignment",
		},
		{
			name:   "if prior assignment",
			source: `value = 0; if true { value = 1; } result = value;`,
		},
		{
			name:   "else if all assign",
			source: `if true { value = 1; } else if false { value = 2; } else { value = 3; } result = value;`,
		},
		{
			name:   "loop assignment not definite",
			source: `for item in [] { value = 1; } result = value;`,
			want:   "used before assignment",
		},
		{
			name:   "loop prior assignment",
			source: `value = 0; for item in [] { value = 1; } result = value;`,
		},
		{
			name:   "loop binding after loop",
			source: `for item in [] { value = item; } result = item;`,
			want:   "undefined name",
		},
		{
			name:   "loop binding inside body",
			source: `for item in [1] { value = item; }`,
		},
		{
			name:   "loop key and value",
			source: `for key, value in {"a": 1} { result = key + value; }`,
		},
		{
			name:   "callback captures assigned file name",
			source: `value = 1; handler = func() { result = value; };`,
		},
		{
			name:   "callback captures unassigned file name",
			source: `handler = func() { result = value; }; value = 1;`,
			want:   "undefined name",
		},
		{
			name:   "callback captures outer local",
			source: `main = func() { value = 1; inner = func() { result = value; }; };`,
		},
		{
			name:   "callback captures unassigned outer local",
			source: `main = func() { inner = func() { result = value; }; value = 1; };`,
			want:   "undefined name",
		},
		{
			name:   "callback local shadows file",
			source: `value = 1; handler = func() { value = 2; result = value; };`,
		},
		{
			name:   "callback local read before shadow assignment",
			source: `value = 1; handler = func() { result = value; value = 2; };`,
			want:   "used before assignment",
		},
		{
			name:   "callback parameter shadows file",
			source: `value = 1; handler = func(value) { result = value; };`,
		},
		{
			name:   "loop binding captured",
			source: `handler = null; for item in [1] { handler = func() { result = item; }; }`,
		},
		{
			name:   "nested local",
			source: `main = func() { inner = func() { value = 1; result = value; }; };`,
		},
		{
			name:   "nested local read before assignment",
			source: `main = func() { inner = func() { result = value; value = 1; }; };`,
			want:   "used before assignment",
		},
		{
			name:   "if then assigns else returns",
			source: `main = func() { if true { value = 1; } else { return; } result = value; };`,
		},
		{
			name:   "if then returns else assigns",
			source: `main = func() { if true { return; } else { value = 1; } result = value; };`,
		},
		{
			name:   "if then returns no else",
			source: `main = func() { if true { return; } result = value; value = 1; };`,
			want:   "used before assignment",
		},
		{
			name:   "unreachable after return",
			source: `main = func() { return; result = missing; };`,
		},
		{
			name:   "exit is a regular identifier",
			source: `exit = func() { return; }; exit();`,
		},
		{
			name:   "top-level return",
			source: `value = 1; return; value = missing;`,
		},
		{
			name:   "top-level return value",
			source: `return null;`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := compileSource(t, test.source)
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
