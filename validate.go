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
	inLoop bool
}

func newValidator(modules map[string]Module) *validator {
	return &validator{modules: modules}
}

func (v *validator) validateNode(node any, ctx validationContext) error {
	switch n := node.(type) {
	case *stmt:
		switch {
		case n.Return != nil:
			if n.Return.Value != nil {
				return v.validateNode(n.Return.Value, ctx)
			}

			return nil
		case n.Break:
			if !ctx.inLoop {
				return fmt.Errorf("%s: break outside loop", n.Pos)
			}

			return nil
		case n.Continue:
			if !ctx.inLoop {
				return fmt.Errorf("%s: continue outside loop", n.Pos)
			}

			return nil
		case n.If != nil:
			return v.validateNode(n.If, ctx)
		case n.For != nil:
			return v.validateNode(n.For, ctx)
		case n.Assign != nil:
			return v.validateNode(n.Assign, ctx)
		case n.IncDec != nil:
			return v.validateNode(n.IncDec.Target, ctx)
		case n.Expr != nil:
			return v.validateNode(n.Expr, ctx)
		}
	case *ifStmt:
		if err := v.validateNode(n.Cond, ctx); err != nil {
			return err
		}

		for _, s := range n.Then {
			if err := v.validateNode(s, ctx); err != nil {
				return err
			}
		}

		if n.Else != nil {
			return v.validateNode(n.Else, ctx)
		}
	case *elseBranch:
		if n.If != nil {
			return v.validateNode(n.If, ctx)
		}

		for _, s := range n.Block {
			if err := v.validateNode(s, ctx); err != nil {
				return err
			}
		}
	case *forStmt:
		if n.First == "module" || n.Second == "module" {
			return fmt.Errorf("%s: cannot shadow module", n.Pos)
		}

		if err := v.validateNode(n.Iter, ctx); err != nil {
			return err
		}

		body := ctx
		body.inLoop = true

		for _, s := range n.Body {
			if err := v.validateNode(s, body); err != nil {
				return err
			}
		}
	case *assignStmt:
		for _, lvalue := range n.Targets {
			if err := v.validateNode(lvalue, ctx); err != nil {
				return err
			}
		}

		return v.validateNode(n.Value, ctx)
	case *target:
		if n.Root == "module" {
			return fmt.Errorf("%s: cannot shadow module", n.Pos)
		}

		for _, op := range n.Ops {
			if err := v.validateNode(op, ctx); err != nil {
				return err
			}
		}
	case *targetOp:
		if n.Index != nil {
			return v.validateNode(n.Index, ctx)
		}
	case *literalExpr:
		return nil
	case *identExpr:
		if n.Name == "module" {
			return fmt.Errorf("%s: module must be called directly", n.Pos)
		}
	case *unaryExpr:
		return v.validateNode(n.Value, ctx)
	case *binaryExpr:
		if err := v.validateNode(n.Left, ctx); err != nil {
			return err
		}

		return v.validateNode(n.Right, ctx)
	case *callExpr:
		if callee, ok := n.Callee.(*identExpr); ok && callee.Name == "module" {
			if len(n.Args) != 1 {
				return fmt.Errorf("%s: module expects one string literal", n.Pos)
			}

			literal, ok := n.Args[0].(*literalExpr)
			if !ok || literal.Kind != literalString {
				return fmt.Errorf("%s: module argument must be a string literal", n.Pos)
			}

			if _, ok := v.modules[literal.Value]; !ok {
				return fmt.Errorf("%s: module %q is not registered", literal.Pos, literal.Value)
			}

			return nil
		}

		if err := v.validateNode(n.Callee, ctx); err != nil {
			return err
		}

		for _, arg := range n.Args {
			if err := v.validateNode(arg, ctx); err != nil {
				return err
			}
		}
	case *indexExpr:
		if err := v.validateNode(n.Target, ctx); err != nil {
			return err
		}

		return v.validateNode(n.Index, ctx)
	case *fieldExpr:
		return v.validateNode(n.Target, ctx)
	case *funcExpr:
		if slices.Contains(n.Params, "module") {
			return fmt.Errorf("%s: cannot shadow module", n.Pos)
		}

		body := validationContext{}

		for _, s := range n.Body {
			if err := v.validateNode(s, body); err != nil {
				return err
			}
		}
	case *arrayExpr:
		for _, value := range n.Values {
			if err := v.validateNode(value, ctx); err != nil {
				return err
			}
		}
	case *mapExpr:
		for _, entry := range n.Entries {
			if err := v.validateNode(entry, ctx); err != nil {
				return err
			}
		}
	case *mapEntry:
		if err := v.validateNode(n.Key, ctx); err != nil {
			return err
		}

		return v.validateNode(n.Value, ctx)
	}

	return nil
}

func (v *validator) validateFile(f *file) error {
	for _, imp := range f.Imports {
		if imp.Alias == "module" {
			return fmt.Errorf("%s: cannot shadow module", imp.Pos)
		}
	}

	for _, s := range f.Body {
		if err := v.validateNode(s, validationContext{}); err != nil {
			return err
		}
	}

	return nil
}

func (v *validator) validate(program *Program) error {
	for _, name := range slices.Sorted(maps.Keys(program.files)) {
		if err := v.validateFile(program.files[name]); err != nil {
			return err
		}
	}

	return nil
}
