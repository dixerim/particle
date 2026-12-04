package particle

import (
	"fmt"
	"io/fs"
	"maps"
	"path"
	"strings"

	"github.com/alecthomas/participle/v2/lexer"
)

// Compiler parses a Particle script and resolves its source imports.
type Compiler struct {
	fSys    fs.FS
	entry   string
	modules map[string]Module
	files   map[string]*file
	active  map[string]bool
}

// Program is a compiled Particle script and its registered native modules.
// It is immutable after Compile and can be shared by concurrent callbacks.
type Program struct {
	entry   string
	files   map[string]*file
	modules map[string]Module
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
		if !strings.HasPrefix(imp.Path, "./") && !strings.HasPrefix(imp.Path, "../") {
			return fmt.Errorf("%s: import %q must start with \"./\" or \"../\"", name, imp.Path)
		}

		if path.Ext(imp.Path) != ".ptc" {
			return fmt.Errorf("%s: import %q must end with .ptc", name, imp.Path)
		}

		targetName := path.Join(path.Dir(name), imp.Path)
		if !fs.ValidPath(targetName) {
			return fmt.Errorf("%s: import %q escapes the filesystem root", name, imp.Path)
		}

		if err = c.compileFile(targetName); err != nil {
			return fmt.Errorf("%s: import %q: %w", name, imp.Path, err)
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

// RegisterModules adds several host modules to the compiler.
func (c *Compiler) RegisterModules(modules ...Module) error {
	for _, module := range modules {
		if err := c.RegisterModule(module); err != nil {
			return err
		}
	}

	return nil
}

// Compile parses the entry file, its imports, and validates the program.
func (c *Compiler) Compile() (*Program, error) {
	if c.entry == "." || !fs.ValidPath(c.entry) {
		return nil, fmt.Errorf("invalid entry point %q", c.entry)
	}

	if path.Ext(c.entry) != ".ptc" {
		return nil, fmt.Errorf("entry point %q must end with .ptc", c.entry)
	}

	c.files = make(map[string]*file)
	c.active = make(map[string]bool)

	if err := c.compileFile(c.entry); err != nil {
		return nil, err
	}

	program := &Program{
		entry:   c.entry,
		files:   c.files,
		modules: maps.Clone(c.modules),
	}
	if err := newValidator(c.modules).validate(program); err != nil {
		return nil, err
	}

	if err := newResolver(program).resolve(); err != nil {
		return nil, err
	}

	return program, nil
}
