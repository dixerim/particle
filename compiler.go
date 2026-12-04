package particle

import (
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/alecthomas/participle/v2/lexer"
)

// Module is a host module registered with a compiler.
type Module interface {
	Name() string
}

// Compiler parses a Particle script and resolves its source imports.
type Compiler struct {
	fSys    fs.FS
	entry   string
	modules map[string]Module
	files   map[string]*file
	active  map[string]bool
}

// Program is a compiled Particle script.
type Program struct {
	files map[string]*file
}

// NewCompiler creates a compiler for entry inside fSys.
func NewCompiler(fSys fs.FS, entry string) *Compiler {
	return &Compiler{
		fSys:    fSys,
		entry:   path.Clean(entry),
		modules: make(map[string]Module),
		files:   make(map[string]*file),
		active:  make(map[string]bool),
	}
}

func (c *Compiler) validate(name string, node any) error {
	switch n := node.(type) {
	case *file:
		for _, imp := range n.Imports {
			if imp.Alias == "module" {
				return fmt.Errorf("%s: cannot shadow module", name)
			}
		}

		for _, s := range n.Body {
			if err := c.validate(name, s); err != nil {
				return err
			}
		}
	case *stmt:
		switch {
		case n.If != nil:
			return c.validate(name, n.If)
		case n.For != nil:
			return c.validate(name, n.For)
		case n.Assign != nil:
			return c.validate(name, n.Assign)
		case n.Expr != nil:
			return c.validate(name, n.Expr)
		}
	case *ifStmt:
		if err := c.validate(name, n.Cond); err != nil {
			return err
		}

		for _, s := range n.Then {
			if err := c.validate(name, s); err != nil {
				return err
			}
		}

		if n.Else != nil {
			return c.validate(name, n.Else)
		}
	case *elseBranch:
		if n.If != nil {
			return c.validate(name, n.If)
		}

		for _, s := range n.Block {
			if err := c.validate(name, s); err != nil {
				return err
			}
		}
	case *forStmt:
		if n.First == "module" || n.Second == "module" {
			return fmt.Errorf("%s: cannot shadow module", name)
		}

		if err := c.validate(name, n.Iter); err != nil {
			return err
		}

		for _, s := range n.Body {
			if err := c.validate(name, s); err != nil {
				return err
			}
		}
	case *assignStmt:
		for _, lvalue := range n.Targets {
			if err := c.validate(name, lvalue); err != nil {
				return err
			}
		}

		return c.validate(name, n.Value)
	case *target:
		if n.Root == "module" {
			return fmt.Errorf("%s: cannot shadow module", name)
		}

		for _, op := range n.Ops {
			if err := c.validate(name, op); err != nil {
				return err
			}
		}
	case *targetOp:
		if n.Index != nil {
			return c.validate(name, n.Index)
		}
	case *literalExpr:
		return nil
	case *identExpr:
		if n.Name == "module" {
			return fmt.Errorf("%s: module must be called directly", name)
		}
	case *unaryExpr:
		return c.validate(name, n.Value)
	case *binaryExpr:
		if err := c.validate(name, n.Left); err != nil {
			return err
		}

		return c.validate(name, n.Right)
	case *callExpr:
		if callee, ok := n.Callee.(*identExpr); ok && callee.Name == "module" {
			if len(n.Args) != 1 {
				return fmt.Errorf("%s: module expects one string literal", name)
			}

			literal, ok := n.Args[0].(*literalExpr)
			if !ok || literal.Kind != literalString {
				return fmt.Errorf("%s: module argument must be a string literal", name)
			}

			if _, ok := c.modules[literal.Value]; !ok {
				return fmt.Errorf("%s: module %q is not registered", name, literal.Value)
			}

			return nil
		}

		if err := c.validate(name, n.Callee); err != nil {
			return err
		}

		for _, arg := range n.Args {
			if err := c.validate(name, arg); err != nil {
				return err
			}
		}
	case *indexExpr:
		if err := c.validate(name, n.Target); err != nil {
			return err
		}

		return c.validate(name, n.Index)
	case *fieldExpr:
		return c.validate(name, n.Target)
	case *funcExpr:
		if slices.Contains(n.Params, "module") {
			return fmt.Errorf("%s: cannot shadow module", name)
		}

		for _, s := range n.Body {
			if err := c.validate(name, s); err != nil {
				return err
			}
		}
	case *arrayExpr:
		for _, value := range n.Values {
			if err := c.validate(name, value); err != nil {
				return err
			}
		}
	case *mapExpr:
		for _, entry := range n.Entries {
			if err := c.validate(name, entry); err != nil {
				return err
			}
		}
	case *mapEntry:
		if err := c.validate(name, n.Key); err != nil {
			return err
		}

		return c.validate(name, n.Value)
	}

	return nil
}

func (c *Compiler) compileFile(name string) error {
	if _, ok := c.files[name]; ok {
		return nil
	}

	if c.active[name] {
		return fmt.Errorf("%s: import cycle", name)
	}

	source, err := fs.ReadFile(c.fSys, name)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	lexerInstance, err := languageLexer.LexString(name, string(source))
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	peeker, err := lexer.Upgrade(lexerInstance, commentToken, whitespaceToken)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	f, err := (&parser{lex: peeker}).parseFile()
	if err != nil {
		return err
	}

	if err = c.validate(name, f); err != nil {
		return err
	}

	c.active[name] = true

	for _, imp := range f.Imports {
		if err = c.compileFile(path.Join(path.Dir(name), imp.Path)); err != nil {
			return err
		}
	}

	delete(c.active, name)
	c.files[name] = f

	return nil
}

// RegisterModule adds a host module to the compiler.
func (c *Compiler) RegisterModule(m Module) error {
	name := m.Name()
	if _, ok := c.modules[name]; ok {
		return fmt.Errorf("%s: module is already registered", name)
	}

	c.modules[name] = m

	return nil
}

// Compile parses the entry file and all of its imports.
func (c *Compiler) Compile() (*Program, error) {
	c.files = make(map[string]*file)
	c.active = make(map[string]bool)

	if err := c.compileFile(c.entry); err != nil {
		return nil, err
	}

	return &Program{files: c.files}, nil
}
