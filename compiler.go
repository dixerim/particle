package particle

import (
	"fmt"
	"io/fs"
	"maps"
	"path"
	"strings"
	"sync"

	"github.com/alecthomas/participle/v2/lexer"
)

// Compiler registers native modules and compiles Particle scripts. A compiler
// may be reused for sequential compilations, but not concurrently.
type Compiler struct {
	modules map[string]Module
	files   map[string]*file
	active  map[string]bool
}

// Program is a compiled Particle script and its registered native modules.
// The compiled script is immutable and can be shared by concurrent callbacks.
// Configuration may be run once per Program; a second Configure call fails.
type Program struct {
	entry   string
	files   map[string]*file
	modules map[string]Module

	configureMtx sync.Mutex
	configured   bool
}

// NewCompiler creates a compiler with no registered modules.
func NewCompiler() *Compiler {
	return &Compiler{
		modules: make(map[string]Module),
	}
}

func (c *Compiler) compileFile(fSys fs.FS, name string) error {
	if _, ok := c.files[name]; ok {
		return nil
	}

	if c.active[name] {
		return fmt.Errorf("%s: import cycle", name)
	}

	source, err := fs.ReadFile(fSys, name)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	lexerInstance, err := languageLexer.LexString(name, string(source))
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	peeker, err := lexer.Upgrade(lexerInstance, commentToken, whitespaceToken)
	if err != nil {
		return err
	}

	f, err := (&parser{lex: peeker}).parseFile()
	if err != nil {
		return err
	}

	c.active[name] = true

	for _, imp := range f.Imports {
		if !strings.HasPrefix(imp.Path, "./") && !strings.HasPrefix(imp.Path, "../") {
			return fmt.Errorf("%s: import %q must start with \"./\" or \"../\"", imp.Pos, imp.Path)
		}

		if path.Ext(imp.Path) != ".ptc" {
			return fmt.Errorf("%s: import %q must end with .ptc", imp.Pos, imp.Path)
		}

		targetName := path.Join(path.Dir(name), imp.Path)
		if !fs.ValidPath(targetName) {
			return fmt.Errorf("%s: import %q escapes the filesystem root", imp.Pos, imp.Path)
		}

		if err = c.compileFile(fSys, targetName); err != nil {
			return fmt.Errorf("%s: import %q: %w", imp.Pos, imp.Path, err)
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
func (c *Compiler) Compile(fSys fs.FS, entry string) (*Program, error) {
	entry = path.Clean(entry)

	if entry == "." || !fs.ValidPath(entry) {
		return nil, fmt.Errorf("invalid entry point %q", entry)
	}

	if path.Ext(entry) != ".ptc" {
		return nil, fmt.Errorf("entry point %q must end with .ptc", entry)
	}

	c.files = make(map[string]*file)
	c.active = make(map[string]bool)

	if err := c.compileFile(fSys, entry); err != nil {
		return nil, err
	}

	program := &Program{
		entry:   entry,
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
