package particle

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/alecthomas/participle/v2/lexer"
)

type nameAnalysis struct {
	info        *fileInfo
	locals      map[string]bool
	captured    map[string]bool
	assigned    map[string]bool
	bindings    []map[string]bool
	free        map[string]bool
	freeImports map[importRef]bool
}

func (a *nameAnalysis) clone() *nameAnalysis {
	clone := *a
	clone.assigned = maps.Clone(a.assigned)
	clone.bindings = slices.Clone(a.bindings)

	return &clone
}

func (a *nameAnalysis) snapshot() map[string]bool {
	captured := maps.Clone(a.captured)

	for name := range a.locals {
		if a.assigned[name] {
			captured[name] = true
		} else {
			delete(captured, name)
		}
	}

	for _, binding := range a.bindings {
		for name := range binding {
			captured[name] = true
		}
	}

	return captured
}

func (a *nameAnalysis) owned(name string) bool {
	if a.locals[name] {
		return true
	}

	for _, binding := range slices.Backward(a.bindings) {
		if binding[name] {
			return true
		}
	}

	return false
}

func (a *nameAnalysis) special(name string) bool {
	if name == "module" {
		return true
	}

	_, ok := a.info.imports[name]

	return ok
}

func (a *nameAnalysis) readName(name string, pos lexer.Position) error {
	for _, binding := range slices.Backward(a.bindings) {
		if binding[name] {
			return nil
		}
	}

	if a.locals[name] {
		if !a.assigned[name] {
			return fmt.Errorf("%s: %q is used before assignment", pos, name)
		}

		return nil
	}

	if a.captured[name] {
		if a.free != nil {
			a.free[name] = true
		}

		return nil
	}

	return fmt.Errorf("%s: undefined name %q", pos, name)
}

func (a *nameAnalysis) assignName(name string) {
	if a.special(name) {
		return
	}

	for _, binding := range slices.Backward(a.bindings) {
		if binding[name] {
			return
		}
	}

	a.assigned[name] = true
}

func (a *nameAnalysis) stmt(s *stmt) error {
	switch {
	case s.Return != nil:
		if s.Return.Value != nil {
			return a.expr(s.Return.Value)
		}

		return nil
	case s.If != nil:
		return a.ifStmt(s.If)
	case s.For != nil:
		return a.forStmt(s.For)
	case s.Assign != nil:
		return a.assign(s.Assign)
	case s.IncDec != nil:
		return a.incDec(s.IncDec)
	case s.Expr != nil:
		return a.expr(s.Expr)
	}

	return nil
}

func (a *nameAnalysis) stmtTerminates(s *stmt) bool {
	if s.Return != nil || s.Break || s.Continue {
		return true
	}

	if s.If != nil {
		return a.ifTerminates(s.If)
	}

	return false
}

func (a *nameAnalysis) ifTerminates(n *ifStmt) bool {
	return n.Else != nil && a.blockTerminates(n.Then) && a.elseBranchTerminates(n.Else)
}

func (a *nameAnalysis) elseBranchTerminates(n *elseBranch) bool {
	if n.If != nil {
		return a.ifTerminates(n.If)
	}

	return a.blockTerminates(n.Block)
}

func (a *nameAnalysis) blockTerminates(body []*stmt) bool {
	return slices.ContainsFunc(body, a.stmtTerminates)
}

func (a *nameAnalysis) block(body []*stmt) error {
	for _, s := range body {
		if err := a.stmt(s); err != nil {
			return err
		}

		if a.stmtTerminates(s) {
			break
		}
	}

	return nil
}

func (a *nameAnalysis) ifStmt(n *ifStmt) error {
	if err := a.expr(n.Cond); err != nil {
		return err
	}

	then := a.clone()
	if err := then.block(n.Then); err != nil {
		return err
	}

	otherwise := a.clone()
	if n.Else != nil {
		if err := otherwise.elseBranch(n.Else); err != nil {
			return err
		}
	}

	thenTerminates := a.blockTerminates(n.Then)
	elseTerminates := n.Else != nil && a.elseBranchTerminates(n.Else)

	switch {
	case thenTerminates && elseTerminates:
		a.assigned = then.assigned
	case thenTerminates:
		a.assigned = otherwise.assigned
	case elseTerminates:
		a.assigned = then.assigned
	default:
		merged := make(map[string]bool)

		for name := range then.assigned {
			if otherwise.assigned[name] {
				merged[name] = true
			}
		}

		a.assigned = merged
	}

	return nil
}

func (a *nameAnalysis) elseBranch(n *elseBranch) error {
	if n.If != nil {
		return a.ifStmt(n.If)
	}

	return a.block(n.Block)
}

func (a *nameAnalysis) forStmt(n *forStmt) error {
	if err := a.expr(n.Iter); err != nil {
		return err
	}

	body := a.clone()
	binding := map[string]bool{n.First: true}

	if n.Second != "" {
		binding[n.Second] = true
	}

	body.bindings = append(body.bindings, binding)

	return body.block(n.Body)
}

func (a *nameAnalysis) assign(n *assignStmt) error {
	for _, lvalue := range n.Targets {
		if err := a.target(lvalue); err != nil {
			return err
		}
	}

	if n.Op != "=" {
		for _, lvalue := range n.Targets {
			if len(lvalue.Ops) != 0 {
				continue
			}

			if err := a.readName(lvalue.Root, lvalue.Pos); err != nil {
				return err
			}
		}
	}

	if err := a.expr(n.Value); err != nil {
		return err
	}

	if n.Op == "=" {
		for _, lvalue := range n.Targets {
			if len(lvalue.Ops) == 0 {
				a.assignName(lvalue.Root)
			}
		}
	}

	return nil
}

func (a *nameAnalysis) incDec(n *incDecStmt) error {
	if err := a.target(n.Target); err != nil {
		return err
	}

	if len(n.Target.Ops) == 0 {
		return a.readName(n.Target.Root, n.Target.Pos)
	}

	return nil
}

func (a *nameAnalysis) target(t *target) error {
	if len(t.Ops) == 0 {
		return nil
	}

	if !a.special(t.Root) {
		if err := a.readName(t.Root, t.Pos); err != nil {
			return err
		}
	}

	for _, op := range t.Ops {
		if op.Index != nil {
			if err := a.expr(op.Index); err != nil {
				return err
			}
		}
	}

	return nil
}

func (a *nameAnalysis) expr(e expr) error {
	switch n := e.(type) {
	case *literalExpr:
		return nil
	case *identExpr:
		if a.special(n.Name) {
			return nil
		}

		return a.readName(n.Name, n.Pos)
	case *unaryExpr:
		return a.expr(n.Value)
	case *binaryExpr:
		if err := a.expr(n.Left); err != nil {
			return err
		}

		return a.expr(n.Right)
	case *callExpr:
		if callee, ok := n.Callee.(*identExpr); ok && a.special(callee.Name) {
			// Builtins and import namespaces are checked by the validator and resolver.
		} else if err := a.expr(n.Callee); err != nil {
			return err
		}

		for _, arg := range n.Args {
			if err := a.expr(arg); err != nil {
				return err
			}
		}
	case *indexExpr:
		if namespace, ok := n.Target.(*identExpr); ok && a.special(namespace.Name) {
			// Builtins and import namespaces are checked by the validator and resolver.
		} else if err := a.expr(n.Target); err != nil {
			return err
		}

		return a.expr(n.Index)
	case *fieldExpr:
		if alias, ok := n.Target.(*identExpr); ok {
			if _, imported := a.info.imports[alias.Name]; imported {
				if a.freeImports != nil {
					a.freeImports[importRef{Alias: alias.Name, Name: n.Name}] = true
				}

				return nil
			}

			if alias.Name == "module" {
				return nil
			}
		}

		return a.expr(n.Target)
	case *funcExpr:
		return a.funcExpr(n)
	case *arrayExpr:
		for _, value := range n.Values {
			if err := a.expr(value); err != nil {
				return err
			}
		}
	case *mapExpr:
		for _, entry := range n.Entries {
			if err := a.expr(entry.Key); err != nil {
				return err
			}

			if err := a.expr(entry.Value); err != nil {
				return err
			}
		}
	}

	return nil
}

func (a *nameAnalysis) funcExpr(n *funcExpr) error {
	locals := newDeclarationSet()

	for _, param := range n.Params {
		locals.names[param] = true
	}

	locals.collectBlock(n.Body, map[string]bool{})

	assigned := make(map[string]bool, len(n.Params))

	for _, param := range n.Params {
		assigned[param] = true
	}

	child := &nameAnalysis{
		info:        a.info,
		locals:      locals.names,
		captured:    a.snapshot(),
		assigned:    assigned,
		free:        make(map[string]bool),
		freeImports: make(map[importRef]bool),
	}

	if err := child.block(n.Body); err != nil {
		return err
	}

	n.Free = slices.Sorted(maps.Keys(child.free))

	refs := slices.Collect(maps.Keys(child.freeImports))
	slices.SortFunc(refs, func(left, right importRef) int {
		return cmp.Or(cmp.Compare(left.Alias, right.Alias), cmp.Compare(left.Name, right.Name))
	})

	n.FreeImports = refs

	if a.free != nil {
		for name := range child.free {
			if !a.owned(name) {
				a.free[name] = true
			}
		}
	}

	if a.freeImports != nil {
		for ref := range child.freeImports {
			a.freeImports[ref] = true
		}
	}

	return nil
}

func (r *resolver) analyzeNames() error {
	for _, name := range slices.Sorted(maps.Keys(r.files)) {
		info := r.files[name]
		analysis := &nameAnalysis{
			info:     info,
			locals:   info.declarations.names,
			captured: make(map[string]bool),
			assigned: make(map[string]bool),
		}

		if err := analysis.block(r.sources[name].Body); err != nil {
			return err
		}
	}

	return nil
}
