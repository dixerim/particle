package particle

import (
	"fmt"
	"maps"
	"slices"
)

type validator struct {
	modules map[string]Module
}

type validationContext struct {
	inFunc bool
	inLoop bool
}

func newValidator(modules map[string]Module) *validator {
	return &validator{modules: modules}
}

func (v *validator) validateNode(name string, node any, ctx validationContext) error {
	switch n := node.(type) {
	case *stmt:
		switch {
		case n.Return:
			if !ctx.inFunc {
				return fmt.Errorf("%s: return outside callback", name)
			}

			return nil
		case n.Break:
			if !ctx.inLoop {
				return fmt.Errorf("%s: break outside loop", name)
			}

			return nil
		case n.Continue:
			if !ctx.inLoop {
				return fmt.Errorf("%s: continue outside loop", name)
			}

			return nil
		case n.If != nil:
			return v.validateNode(name, n.If, ctx)
		case n.For != nil:
			return v.validateNode(name, n.For, ctx)
		case n.Assign != nil:
			return v.validateNode(name, n.Assign, ctx)
		case n.Expr != nil:
			return v.validateNode(name, n.Expr, ctx)
		}
	case *ifStmt:
		if err := v.validateNode(name, n.Cond, ctx); err != nil {
			return err
		}

		for _, s := range n.Then {
			if err := v.validateNode(name, s, ctx); err != nil {
				return err
			}
		}

		if n.Else != nil {
			return v.validateNode(name, n.Else, ctx)
		}
	case *elseBranch:
		if n.If != nil {
			return v.validateNode(name, n.If, ctx)
		}

		for _, s := range n.Block {
			if err := v.validateNode(name, s, ctx); err != nil {
				return err
			}
		}
	case *forStmt:
		if n.First == "module" || n.Second == "module" {
			return fmt.Errorf("%s: cannot shadow module", name)
		}

		if n.First == "exit" || n.Second == "exit" {
			return fmt.Errorf("%s: cannot shadow exit", name)
		}

		if err := v.validateNode(name, n.Iter, ctx); err != nil {
			return err
		}

		body := ctx
		body.inLoop = true

		for _, s := range n.Body {
			if err := v.validateNode(name, s, body); err != nil {
				return err
			}
		}
	case *assignStmt:
		for _, lvalue := range n.Targets {
			if err := v.validateNode(name, lvalue, ctx); err != nil {
				return err
			}
		}

		return v.validateNode(name, n.Value, ctx)
	case *target:
		if n.Root == "module" {
			return fmt.Errorf("%s: cannot shadow module", name)
		}

		if n.Root == "exit" {
			return fmt.Errorf("%s: cannot shadow exit", name)
		}

		for _, op := range n.Ops {
			if err := v.validateNode(name, op, ctx); err != nil {
				return err
			}
		}
	case *targetOp:
		if n.Index != nil {
			return v.validateNode(name, n.Index, ctx)
		}
	case *literalExpr:
		return nil
	case *identExpr:
		if n.Name == "module" {
			return fmt.Errorf("%s: module must be called directly", name)
		}

		if n.Name == "exit" {
			return fmt.Errorf("%s: exit must be called directly", name)
		}
	case *unaryExpr:
		return v.validateNode(name, n.Value, ctx)
	case *binaryExpr:
		if err := v.validateNode(name, n.Left, ctx); err != nil {
			return err
		}

		return v.validateNode(name, n.Right, ctx)
	case *callExpr:
		if callee, ok := n.Callee.(*identExpr); ok && callee.Name == "module" {
			if len(n.Args) != 1 {
				return fmt.Errorf("%s: module expects one string literal", name)
			}

			literal, ok := n.Args[0].(*literalExpr)
			if !ok || literal.Kind != literalString {
				return fmt.Errorf("%s: module argument must be a string literal", name)
			}

			if _, ok := v.modules[literal.Value]; !ok {
				return fmt.Errorf("%s: module %q is not registered", name, literal.Value)
			}

			return nil
		}

		if callee, ok := n.Callee.(*identExpr); ok && callee.Name == "exit" {
			if len(n.Args) != 0 {
				return fmt.Errorf("%s: exit takes no arguments", name)
			}

			if ctx.inFunc {
				return fmt.Errorf("%s: exit is not available in callbacks", name)
			}

			return nil
		}

		if err := v.validateNode(name, n.Callee, ctx); err != nil {
			return err
		}

		for _, arg := range n.Args {
			if err := v.validateNode(name, arg, ctx); err != nil {
				return err
			}
		}
	case *indexExpr:
		if err := v.validateNode(name, n.Target, ctx); err != nil {
			return err
		}

		return v.validateNode(name, n.Index, ctx)
	case *fieldExpr:
		return v.validateNode(name, n.Target, ctx)
	case *funcExpr:
		if slices.Contains(n.Params, "module") {
			return fmt.Errorf("%s: cannot shadow module", name)
		}

		if slices.Contains(n.Params, "exit") {
			return fmt.Errorf("%s: cannot shadow exit", name)
		}

		body := validationContext{inFunc: true}

		for _, s := range n.Body {
			if err := v.validateNode(name, s, body); err != nil {
				return err
			}
		}
	case *arrayExpr:
		for _, value := range n.Values {
			if err := v.validateNode(name, value, ctx); err != nil {
				return err
			}
		}
	case *mapExpr:
		for _, entry := range n.Entries {
			if err := v.validateNode(name, entry, ctx); err != nil {
				return err
			}
		}
	case *mapEntry:
		if err := v.validateNode(name, n.Key, ctx); err != nil {
			return err
		}

		return v.validateNode(name, n.Value, ctx)
	}

	return nil
}

func (v *validator) validateFile(name string, f *file) error {
	for _, imp := range f.Imports {
		if imp.Alias == "module" {
			return fmt.Errorf("%s: cannot shadow module", name)
		}

		if imp.Alias == "exit" {
			return fmt.Errorf("%s: cannot shadow exit", name)
		}
	}

	for _, s := range f.Body {
		if err := v.validateNode(name, s, validationContext{}); err != nil {
			return err
		}
	}

	return nil
}

func (v *validator) validate(program *Program) error {
	for _, name := range slices.Sorted(maps.Keys(program.files)) {
		if err := v.validateFile(name, program.files[name]); err != nil {
			return err
		}
	}

	return nil
}
