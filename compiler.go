package particle

import (
	"fmt"
	"io/fs"
	"path"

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

// Compile parses the entry file, its imports, and validates the program.
func (c *Compiler) Compile() (*Program, error) {
	c.files = make(map[string]*file)
	c.active = make(map[string]bool)

	if err := c.compileFile(c.entry); err != nil {
		return nil, err
	}

	program := &Program{files: c.files}
	if err := newValidator(c.modules).validate(program); err != nil {
		return nil, err
	}

	if err := newResolver(program).resolve(); err != nil {
		return nil, err
	}

	return program, nil
}
