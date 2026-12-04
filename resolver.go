package particle

import (
	"fmt"
	"maps"
	"path"
	"slices"
)

type resolver struct {
	sources map[string]*file
	files   map[string]*fileInfo
}

type fileInfo struct {
	declarations *declarationSet
	imports      map[string]*fileInfo
}

func newResolver(program *Program) *resolver {
	return &resolver{
		sources: program.files,
		files:   make(map[string]*fileInfo, len(program.files)),
	}
}

func (r *resolver) bind(name string) error {
	info := r.files[name]

	for _, imp := range r.sources[name].Imports {
		if _, ok := info.imports[imp.Alias]; ok {
			return fmt.Errorf("%s: duplicate import alias %q", name, imp.Alias)
		}

		if info.declarations.names[imp.Alias] {
			return fmt.Errorf("%s: import alias %q conflicts with declaration", name, imp.Alias)
		}

		targetName := path.Join(path.Dir(name), imp.Path)
		targetInfo, ok := r.files[targetName]
		if !ok {
			return fmt.Errorf("%s: import %q is not loaded", name, imp.Path)
		}

		info.imports[imp.Alias] = targetInfo
	}

	return nil
}

func (r *resolver) validateNode(name string, info *fileInfo, node any) error {
	switch n := node.(type) {
	case *stmt:
		switch {
		case n.Return != nil:
			if n.Return.Value != nil {
				return r.validateNode(name, info, n.Return.Value)
			}

			return nil
		case n.If != nil:
			return r.validateNode(name, info, n.If)
		case n.For != nil:
			return r.validateNode(name, info, n.For)
		case n.Assign != nil:
			return r.validateNode(name, info, n.Assign)
		case n.Expr != nil:
			return r.validateNode(name, info, n.Expr)
		}
	case *ifStmt:
		if err := r.validateNode(name, info, n.Cond); err != nil {
			return err
		}

		for _, s := range n.Then {
			if err := r.validateNode(name, info, s); err != nil {
				return err
			}
		}

		if n.Else != nil {
			return r.validateNode(name, info, n.Else)
		}
	case *elseBranch:
		if n.If != nil {
			return r.validateNode(name, info, n.If)
		}

		for _, s := range n.Block {
			if err := r.validateNode(name, info, s); err != nil {
				return err
			}
		}
	case *forStmt:
		if _, ok := info.imports[n.First]; ok {
			return fmt.Errorf("%s: cannot shadow import alias %q", name, n.First)
		}

		if _, ok := info.imports[n.Second]; ok {
			return fmt.Errorf("%s: cannot shadow import alias %q", name, n.Second)
		}

		if err := r.validateNode(name, info, n.Iter); err != nil {
			return err
		}

		for _, s := range n.Body {
			if err := r.validateNode(name, info, s); err != nil {
				return err
			}
		}
	case *assignStmt:
		for _, lvalue := range n.Targets {
			if err := r.validateNode(name, info, lvalue); err != nil {
				return err
			}
		}

		return r.validateNode(name, info, n.Value)
	case *target:
		if _, ok := info.imports[n.Root]; ok {
			return fmt.Errorf("%s: cannot assign to imported namespace %q", name, n.Root)
		}

		for _, op := range n.Ops {
			if err := r.validateNode(name, info, op); err != nil {
				return err
			}
		}
	case *targetOp:
		if n.Index != nil {
			return r.validateNode(name, info, n.Index)
		}
	case *literalExpr:
		return nil
	case *identExpr:
		if _, ok := info.imports[n.Name]; ok {
			return fmt.Errorf("%s: import namespace %q is not a value", name, n.Name)
		}
	case *unaryExpr:
		return r.validateNode(name, info, n.Value)
	case *binaryExpr:
		if err := r.validateNode(name, info, n.Left); err != nil {
			return err
		}

		return r.validateNode(name, info, n.Right)
	case *callExpr:
		if callee, ok := n.Callee.(*identExpr); ok {
			if _, ok := info.imports[callee.Name]; ok {
				return fmt.Errorf("%s: import namespace %q is not callable", name, callee.Name)
			}
		}

		if err := r.validateNode(name, info, n.Callee); err != nil {
			return err
		}

		for _, arg := range n.Args {
			if err := r.validateNode(name, info, arg); err != nil {
				return err
			}
		}
	case *indexExpr:
		if namespace, ok := n.Target.(*identExpr); ok {
			if _, ok := info.imports[namespace.Name]; ok {
				return fmt.Errorf("%s: import namespace %q is not indexable", name, namespace.Name)
			}
		}

		if err := r.validateNode(name, info, n.Target); err != nil {
			return err
		}

		return r.validateNode(name, info, n.Index)
	case *fieldExpr:
		if namespace, ok := n.Target.(*identExpr); ok {
			if imported, ok := info.imports[namespace.Name]; ok {
				if !imported.declarations.names[n.Name] {
					return fmt.Errorf("%s: %s.%s is not declared", name, namespace.Name, n.Name)
				}

				if n.Name[0] < 'A' || n.Name[0] > 'Z' {
					return fmt.Errorf("%s: %s.%s is private", name, namespace.Name, n.Name)
				}

				return nil
			}
		}

		return r.validateNode(name, info, n.Target)
	case *funcExpr:
		for _, param := range n.Params {
			if _, ok := info.imports[param]; ok {
				return fmt.Errorf("%s: cannot shadow import alias %q", name, param)
			}
		}

		for _, s := range n.Body {
			if err := r.validateNode(name, info, s); err != nil {
				return err
			}
		}
	case *arrayExpr:
		for _, value := range n.Values {
			if err := r.validateNode(name, info, value); err != nil {
				return err
			}
		}
	case *mapExpr:
		for _, entry := range n.Entries {
			if err := r.validateNode(name, info, entry); err != nil {
				return err
			}
		}
	case *mapEntry:
		if err := r.validateNode(name, info, n.Key); err != nil {
			return err
		}

		return r.validateNode(name, info, n.Value)
	}

	return nil
}

func (r *resolver) validateFile(name string) error {
	info := r.files[name]

	for _, s := range r.sources[name].Body {
		if err := r.validateNode(name, info, s); err != nil {
			return err
		}
	}

	return nil
}

func (r *resolver) resolve() error {
	for name, source := range r.sources {
		declarations := newDeclarationSet()
		declarations.collectBlock(source.Body, map[string]bool{})

		r.files[name] = &fileInfo{
			declarations: declarations,
			imports:      make(map[string]*fileInfo),
		}
	}

	for _, name := range slices.Sorted(maps.Keys(r.files)) {
		if err := r.bind(name); err != nil {
			return err
		}
	}

	for _, name := range slices.Sorted(maps.Keys(r.files)) {
		if err := r.validateFile(name); err != nil {
			return err
		}
	}

	return r.analyzeNames()
}
