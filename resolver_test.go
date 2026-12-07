package particle

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestResolverVisibility(t *testing.T) {
	tests := []struct {
		name string
		main string
		lib  string
		want string
	}{
		{
			name: "public access",
			main: `import "./lib.ptc" as lib; value = lib.Public;`,
			lib:  `Public = 1;`,
		},
		{
			name: "public chain",
			main: `import "./lib.ptc" as lib; value = lib.Public.Field;`,
			lib:  `Public = {};`,
		},
		{
			name: "private access",
			main: `import "./lib.ptc" as lib; value = lib.private;`,
			lib:  `private = 1;`,
			want: "is private",
		},
		{
			name: "private chain",
			main: `import "./lib.ptc" as lib; value = lib.private.Field;`,
			lib:  `private = {};`,
			want: "is private",
		},
		{
			name: "unknown name",
			main: `import "./lib.ptc" as lib; value = lib.Missing;`,
			lib:  `Public = 1;`,
			want: "is not declared",
		},
		{
			name: "read-only member",
			main: `import "./lib.ptc" as lib; lib.Public = 2;`,
			lib:  `Public = 1;`,
			want: "cannot assign to imported namespace",
		},
		{
			name: "read-only chain",
			main: `import "./lib.ptc" as lib; lib.Public.Field = 2;`,
			lib:  `Public = {};`,
			want: "cannot assign to imported namespace",
		},
		{
			name: "read-only compound",
			main: `import "./lib.ptc" as lib; lib.Public += 1;`,
			lib:  `Public = 1;`,
			want: "cannot assign to imported namespace",
		},
		{
			name: "read-only increment",
			main: `import "./lib.ptc" as lib; lib.Public++;`,
			lib:  `Public = 1;`,
			want: "cannot assign to imported namespace",
		},
		{
			name: "namespace as value",
			main: `import "./lib.ptc" as lib; value = lib;`,
			lib:  `Public = 1;`,
			want: "is not a value",
		},
		{
			name: "namespace index",
			main: `import "./lib.ptc" as lib; value = lib[0];`,
			lib:  `Public = 1;`,
			want: "is not indexable",
		},
		{
			name: "namespace call",
			main: `import "./lib.ptc" as lib; value = lib();`,
			lib:  `Public = 1;`,
			want: "is not callable",
		},
		{
			name: "func parameter shadow",
			main: `import "./lib.ptc" as lib; main = func(lib) { return; };`,
			lib:  `Public = 1;`,
			want: "cannot shadow import alias",
		},
		{
			name: "for binding shadow",
			main: `import "./lib.ptc" as lib; for lib in [] { break; }`,
			lib:  `Public = 1;`,
			want: "cannot shadow import alias",
		},
		{
			name: "duplicate alias",
			main: `import "./lib.ptc" as lib; import "./lib.ptc" as lib;`,
			lib:  `Public = 1;`,
			want: "duplicate import alias",
		},
		{
			name: "alias conflicts with declaration",
			main: `import "./lib.ptc" as lib; lib = 1;`,
			lib:  `Public = 1;`,
			want: "conflicts with declaration",
		},
		{
			name: "public declaration in if",
			main: `import "./lib.ptc" as lib; value = lib.Public;`,
			lib:  `if true { Public = 1; }`,
		},
		{
			name: "public declaration in for",
			main: `import "./lib.ptc" as lib; value = lib.Public;`,
			lib:  `for item in [] { Public = 1; }`,
		},
		{
			name: "loop binding is not exported",
			main: `import "./lib.ptc" as lib; value = lib.Public;`,
			lib:  `for Public in [] { break; }`,
			want: "is not declared",
		},
		{
			name: "callback local is not exported",
			main: `import "./lib.ptc" as lib; value = lib.Hidden;`,
			lib:  `handler = func() { Hidden = 1; };`,
			want: "is not declared",
		},
		{
			name: "public access inside callback",
			main: `import "./lib.ptc" as lib; handler = func() { value = lib.Public; };`,
			lib:  `Public = 1;`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fSys := fstest.MapFS{
				"main.ptc": &fstest.MapFile{Data: []byte(test.main)},
				"lib.ptc":  &fstest.MapFile{Data: []byte(test.lib)},
			}

			_, err := NewCompiler().Compile(fSys, "main.ptc")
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
